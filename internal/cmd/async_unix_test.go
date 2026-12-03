//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestAsyncJob(t *testing.T) (*Config, *asyncJob) {
	t.Helper()
	config := &Config{CacheDir: t.TempDir()}
	job := &asyncJob{ID: strings.Repeat("0f", 16)}
	if err := os.MkdirAll(job.dir(config), 0o700); err != nil {
		t.Fatal(err)
	}
	return config, job
}

// holdLock takes the lock of a job like a running worker
func holdLock(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockAsyncFile(f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAsyncJobStatus(t *testing.T) {
	config, job := newTestAsyncJob(t)

	if got := job.status(config); got != asyncLost {
		t.Errorf("status without a lock = %v; want asyncLost", got)
	}

	lock := holdLock(t, job.file(config, asyncLockFile))
	if got := job.status(config); got != asyncRunning {
		t.Errorf("status with a held lock = %v; want asyncRunning", got)
	}

	if err := writeAsyncResult(job.dir(config), &asyncResult{Error: "failed"}); err != nil {
		t.Fatal(err)
	}
	if got := job.status(config); got != asyncDone {
		t.Errorf("status with a result = %v; want asyncDone", got)
	}
	_ = lock.Close()

	res, err := job.result(config)
	if err != nil || res.Error != "failed" || res.Diff != nil {
		t.Errorf("result() = %+v, %v", res, err)
	}

	job.cancel(config)
	if _, err := os.Stat(job.dir(config)); !os.IsNotExist(err) {
		t.Errorf("cancel() left %s behind", job.dir(config))
	}
}

func TestWaitAsyncLock(t *testing.T) {
	config, job := newTestAsyncJob(t)
	lock := holdLock(t, job.file(config, asyncLockFile))

	done := make(chan struct{})
	go func() {
		waitAsyncLock(job.file(config, asyncLockFile))
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("waitAsyncLock returned while the lock was held")
	case <-time.After(100 * time.Millisecond):
	}

	_ = lock.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("waitAsyncLock did not return after the lock was released")
	}
}

func TestPruneAsyncJobs(t *testing.T) {
	base := t.TempDir()
	old := time.Now().Add(-2 * asyncPruneAge)
	mkdir := func(name string, mtime time.Time) string {
		dir := filepath.Join(base, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	stale := mkdir(strings.Repeat("1", 32), old)
	fresh := mkdir(strings.Repeat("2", 32), time.Now())
	running := mkdir(strings.Repeat("3", 32), old)
	other := mkdir("not-a-job", old)

	lock := holdLock(t, filepath.Join(running, asyncLockFile))
	defer func() { _ = lock.Close() }()
	if err := os.Chtimes(running, old, old); err != nil {
		t.Fatal(err)
	}

	pruneAsyncJobs(base)

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale job was kept")
	}
	for _, dir := range []string{fresh, running, other} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was pruned", dir)
		}
	}
}
