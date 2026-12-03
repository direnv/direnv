package cmd

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/direnv/direnv/v2/gzenv"
)

// An asynchronous load runs `direnv async-load` as a detached worker that
// evaluates the RC and writes the resulting diff into a job directory under
// the cache directory.  The shell carries the job in DIRENV_LOADING from one
// prompt to the next, and `direnv export --async` applies the result once the
// worker has finished.  While the worker runs it holds a lock on the job's
// lock file, which tells a finished worker apart from one that died.

// asyncPruneAge is how long an unclaimed job directory is kept
const asyncPruneAge = 24 * time.Hour

const (
	asyncLockFile   = "lock"
	asyncLogFile    = "log"
	asyncResultFile = "result.json"
)

// asyncJob describes a load that runs in the background.  It is stored in
// DIRENV_LOADING, which shells started meanwhile inherit.  Owner names the
// shell that started the job, usually by its PID: only that shell cancels the
// job or removes it after applying it, while others may apply it too.
type asyncJob struct {
	ID    string `json:"id"`
	Owner string `json:"owner,omitempty"`
	Path  string `json:"path"`
	Times string `json:"times"`
	PID   int    `json:"pid"`
}

// asyncResult is what the worker writes once the RC has been evaluated.  Diff
// is nil when the RC could not be read at all.
type asyncResult struct {
	Diff  *EnvDiff `json:"diff,omitempty"`
	Error string   `json:"error,omitempty"`
}

type asyncStatus int

const (
	asyncRunning asyncStatus = iota
	asyncDone
	asyncLost
)

func asyncBaseDir(config *Config) string {
	return filepath.Join(config.CacheDir, "async")
}

func newAsyncJobID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// validAsyncJobID guards the paths built from a job ID, which comes from the
// environment
func validAsyncJobID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil && strings.ToLower(id) == id
}

// parseAsyncJob decodes DIRENV_LOADING.  It returns nil when the value is
// empty or malformed.
func parseAsyncJob(marker string) *asyncJob {
	if marker == "" {
		return nil
	}
	job := new(asyncJob)
	if err := gzenv.Unmarshal(marker, job); err != nil || !validAsyncJobID(job.ID) {
		logDebug("ignoring invalid %s", DIRENV_LOADING)
		return nil
	}
	return job
}

func (job *asyncJob) marker() string {
	return gzenv.Marshal(job)
}

func (job *asyncJob) dir(config *Config) string {
	return filepath.Join(asyncBaseDir(config), job.ID)
}

func (job *asyncJob) file(config *Config, name string) string {
	return filepath.Join(job.dir(config), name)
}

// unchanged reports whether the RC, and whether it is allowed or denied, are
// still what the job started with
func (job *asyncJob) unchanged() bool {
	times := NewFileTimes()
	if err := times.Unmarshal(job.Times); err != nil {
		return false
	}
	return times.Check() == nil
}

func (job *asyncJob) status(config *Config) asyncStatus {
	switch {
	case fileExists(job.file(config, asyncResultFile)):
		return asyncDone
	case asyncLockHeld(job.file(config, asyncLockFile)):
		return asyncRunning
	case fileExists(job.file(config, asyncResultFile)):
		// The worker finished between the two checks above
		return asyncDone
	default:
		return asyncLost
	}
}

// cancel stops the worker if it still runs and removes the job directory
func (job *asyncJob) cancel(config *Config) {
	if job.status(config) == asyncRunning {
		killAsyncWorker(job.PID)
	}
	_ = os.RemoveAll(job.dir(config))
}

// replayLog copies what the worker printed to stderr, so that the user sees
// the messages of the load once it is applied
func (job *asyncJob) replayLog(config *Config) {
	if data, err := os.ReadFile(job.file(config, asyncLogFile)); err == nil {
		_, _ = os.Stderr.Write(data)
	}
}

func (job *asyncJob) result(config *Config) (*asyncResult, error) {
	data, err := os.ReadFile(job.file(config, asyncResultFile))
	if err != nil {
		return nil, err
	}
	res := new(asyncResult)
	if err := json.Unmarshal(data, res); err != nil {
		return nil, err
	}
	return res, nil
}

// startAsyncJob runs a worker that loads rc on top of previousEnv for the
// shell named by owner
func startAsyncJob(config *Config, rc *RC, previousEnv Env, owner string) (job *asyncJob, cmd *exec.Cmd, err error) {
	base := asyncBaseDir(config)
	if err = os.MkdirAll(base, 0o700); err != nil {
		return
	}
	pruneAsyncJobs(base)

	id, err := newAsyncJobID()
	if err != nil {
		return
	}
	dir := filepath.Join(base, id)
	if err = os.Mkdir(dir, 0o700); err != nil {
		return
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dir)
		}
	}()

	lock, err := os.OpenFile(filepath.Join(dir, asyncLockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = lock.Close() }()
	// Take the lock before the worker starts, so that no check can see the
	// job without it.  The worker inherits it and holds it until it exits.
	if err = lockAsyncFile(lock); err != nil {
		return
	}

	logFile, err := os.OpenFile(filepath.Join(dir, asyncLogFile), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = logFile.Close() }()

	// G204: Subprocess launched with function call as argument or cmd arguments
	// #nosec
	cmd = exec.Command(config.SelfPath, "async-load", dir, rc.path)
	cmd.Dir = config.WorkDir
	cmd.Env = previousEnv.ToGoEnv()
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.ExtraFiles = []*os.File{lock}
	detachProcess(cmd)
	if err = cmd.Start(); err != nil {
		return
	}

	job = &asyncJob{
		ID:    id,
		Owner: owner,
		Path:  rc.path,
		Times: rc.times.Marshal(),
		PID:   cmd.Process.Pid,
	}
	return
}

// waitAsyncWorker waits for up to timeout for the worker to exit and reports
// whether it did.  An interrupt stops waiting early and leaves the worker
// running.
func waitAsyncWorker(cmd *exec.Cmd, timeout time.Duration) bool {
	if timeout <= 0 {
		return false
	}

	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-exited:
		return true
	case <-timer.C:
		logDebug("still loading after %v", timeout)
	case <-interrupt:
		logDebug("interrupted, loading in the background")
	}
	return false
}

// writeAsyncResult writes the result of a worker atomically, so that a
// reader never sees a partial file
func writeAsyncResult(dir string, res *asyncResult) error {
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, asyncResultFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, asyncResultFile))
}

// asyncResultEnv applies the diff of a finished load to previousEnv, which
// may have changed since the load started, and records the new diff
func asyncResultEnv(previousEnv Env, diff *EnvDiff) Env {
	newEnv := diff.Patch(previousEnv)
	newEnv[DIRENV_DIFF] = previousEnv.Diff(newEnv).Serialize()
	return newEnv
}

// pruneAsyncJobs removes the job directories that no shell has claimed for a
// long time, such as those of shells that exited while loading
func pruneAsyncJobs(base string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !validAsyncJobID(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil || time.Since(info.ModTime()) < asyncPruneAge {
			continue
		}
		dir := filepath.Join(base, entry.Name())
		if asyncLockHeld(filepath.Join(dir, asyncLockFile)) {
			continue
		}
		logDebug("pruning %s", dir)
		_ = os.RemoveAll(dir)
	}
}

// userRelPath abbreviates the home directory in path like user_rel_path in
// the stdlib
func userRelPath(env Env, path string) string {
	home := strings.TrimSuffix(env["HOME"], "/")
	if home == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || strings.HasPrefix(rest, "/")) {
		return "~" + rest
	}
	return path
}
