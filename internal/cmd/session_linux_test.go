package cmd

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionStorage(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	open := func() *sessionCache {
		key := make([]byte, 32)
		rand.Read(key)
		cache, err := openSession(dir, key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cache.dir.Close() })
		return cache
	}
	cache := open()
	entry := sessionEntry{Set: Env{"TOKEN": "sensitive-value"}, Expires: time.Now().Add(time.Minute)}
	cache.write("inputs", entry)
	path := filepath.Join(dir, sessionFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("sensitive-value")) {
		t.Fatal("plaintext export in cache")
	}
	if got := cache.read("inputs"); got == nil || got.Set["TOKEN"] != "sensitive-value" {
		t.Fatal("cache did not round-trip")
	}
	if cache.read("other") != nil || open().read("inputs") != nil {
		t.Fatal("reused entry across contexts or keys")
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if cache.read("inputs") != nil {
		t.Fatal("accepted modified entry")
	}
	entry.Expires = time.Now().Add(-time.Minute)
	cache.write("inputs", entry)
	if cache.read("inputs") != nil {
		t.Fatal("accepted expired entry")
	}
}
