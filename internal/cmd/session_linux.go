package cmd

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

// Preserve only the forward patch. Rebuild DIRENV_DIFF from the new caller's
// environment so the cache doesn't need the old values of overwritten variables.
type sessionEntry struct {
	Set     Env
	Unset   []string
	Expires time.Time
}

// Detect replacements and edits even when the modification time is restored.
func sessionStamp(path string) string {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "-"
	}
	if err != nil {
		return ""
	}
	s := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%x:%x:%d:%d:%d", s.Dev, s.Ino, s.Ctim.Sec, s.Ctim.Nsec, info.ModTime().UnixNano())
}

// Bind the encrypted entry to this exact checkout, approval, configuration and
// input environment. Any variable can be read by arbitrary shell code.
func sessionInputs(rc *RC, base Env) string {
	c := rc.config
	if rc.Allowed() != Allowed || !fileExists(rc.allowPath) {
		return ""
	}
	lib := filepath.Join(c.ConfDir, "lib")
	files := []string{c.WorkDir, filepath.Dir(rc.path), rc.path, rc.allowPath, rc.denyPath,
		filepath.Join(c.AllowedRequiredDir(), filepath.Base(rc.denyPath)),
		c.SelfPath, c.BashPath, c.TomlPath, filepath.Join(c.ConfDir, "direnvrc"), filepath.Join(base["HOME"], ".direnvrc"), lib}
	entries, err := os.ReadDir(lib)
	if err != nil && !os.IsNotExist(err) {
		return ""
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".sh" {
			files = append(files, filepath.Join(lib, e.Name()))
		}
	}
	h := sha256.New()
	for _, path := range files {
		v := sessionStamp(path)
		if v == "" {
			return ""
		}
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00", path, v)
	}
	pairs := base.ToGoEnv()
	slices.Sort(pairs)
	for _, s := range pairs {
		_, _ = fmt.Fprintf(h, "%s\x00", s)
	}
	return string(h.Sum(nil))
}

func sessionWatchesValid(rc *RC, e Env) bool {
	if e[DIRENV_REQUIRED] != "" || e[DIRENV_WATCHES] == "" {
		return false
	}
	times := NewFileTimes()
	if times.Unmarshal(e[DIRENV_WATCHES]) != nil || times.Check() != nil {
		return false
	}
	for _, w := range *times.list {
		if w.Stamp == "" || sessionStamp(w.Path) != w.Stamp {
			return false
		}
	}
	return times.CheckOne(rc.path) == nil && times.CheckOne(rc.allowPath) == nil && times.CheckOne(rc.denyPath) == nil
}

func exportWithSession(c *Config, path string, base Env, dir, secret string) (Env, error) {
	key, err := hex.DecodeString(secret)
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("--session-cache requires a 32-byte hex DIRENV_SESSION_KEY")
	}
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("--session-cache requires an absolute directory")
	}
	if c.Env[DIRENV_FILE] != "" || c.Env[DIRENV_DIFF] != "" || c.Env[DIRENV_REQUIRED] != "" || base[DIRENV_WATCHES] != "" {
		return c.EnvFromRC(path, base)
	}
	rc, err := RCFromPath(path, c)
	if err != nil {
		return nil, err
	}
	inputs := sessionInputs(rc, base)
	if inputs == "" {
		return rc.Load(base)
	}
	cache, err := openSession(dir, key)
	if err != nil {
		logDebug("session cache unavailable: %v", err)
		return rc.Load(base)
	}
	defer func() { _ = cache.dir.Close() }()
	stable := func() bool {
		again, err := FindRC(c.WorkDir, c)
		return err == nil && again != nil && sessionInputs(again, base) == inputs
	}
	if entry := cache.read(inputs); entry != nil {
		candidate := base.Copy()
		for _, k := range entry.Unset {
			delete(candidate, k)
		}
		for k, v := range entry.Set {
			candidate[k] = v
		}
		if !stable() {
			return c.EnvFromRC(path, base)
		}
		if candidate[DIRENV_FILE] == path && sessionWatchesValid(rc, candidate) {
			candidate[DIRENV_DIFF] = base.Diff(candidate).Serialize()
			logDebug("session cache hit")
			return candidate, nil
		}
	}
	// Capture each dependency at watch registration, not after evaluation.
	for i, w := range *rc.times.list {
		(*rc.times.list)[i].Stamp = sessionStamp(w.Path)
	}
	next, err := rc.Load(base)
	if err != nil || !sessionWatchesValid(rc, next) || !stable() {
		return next, err
	}
	delta := base.Diff(next)
	delete(delta.Next, DIRENV_DIFF)
	entry := sessionEntry{Set: delta.Next, Expires: time.Now().Add(5 * time.Minute)}
	for k := range delta.Prev {
		if _, ok := delta.Next[k]; !ok {
			entry.Unset = append(entry.Unset, k)
		}
	}
	cache.write(inputs, entry)
	return next, nil
}

type sessionCache struct {
	dir  *os.Root
	aead cipher.AEAD
}

func openSession(dir string, key []byte) (*sessionCache, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err != nil || info.Mode().Perm()&0077 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		_ = root.Close()
		return nil, fmt.Errorf("expected a private session directory owned by the current user")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return &sessionCache{dir: root, aead: aead}, nil
}

const sessionFile = "direnv-session-v1"
const maxSessionSize = 4 << 20

func (s *sessionCache) read(inputs string) *sessionEntry {
	f, err := s.dir.OpenFile(sessionFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSessionSize {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxSessionSize))
	if err != nil {
		return nil
	}
	plain, err := s.aead.Open(nil, nil, raw, []byte(inputs))
	if err != nil {
		return nil
	}
	var entry sessionEntry
	if json.Unmarshal(plain, &entry) != nil || !time.Now().Before(entry.Expires) {
		return nil
	}
	return &entry
}

func (s *sessionCache) write(inputs string, entry sessionEntry) {
	raw, err := json.Marshal(entry)
	if err != nil || len(raw)+s.aead.Overhead() > maxSessionSize {
		return
	}
	sealed := s.aead.Seal(nil, nil, raw, []byte(inputs))
	name := ".direnv-" + rand.Text()
	f, err := s.dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return
	}
	defer func() { _ = s.dir.Remove(name) }()
	_, err = f.Write(sealed)
	if closeErr := f.Close(); closeErr == nil && err == nil {
		_ = s.dir.Rename(name, sessionFile)
	}
}
