//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package cmd

import (
	"errors"
	"os"
	"os/exec"
)

// asyncSupported is false where direnv cannot detach and lock a worker, so
// that every load runs in the foreground
const asyncSupported = false

var errAsyncUnsupported = errors.New("asynchronous loading is not supported on this platform")

func detachProcess(_ *exec.Cmd) {}

func lockAsyncFile(_ *os.File) error {
	return errAsyncUnsupported
}

func asyncLockHeld(_ string) bool {
	return false
}

func waitAsyncLock(_ string) {}

func keepAsyncLock() {}

func killAsyncWorker(_ int) {}

func ignoreTerminalSignals() {}

func notifyAsyncParent(_ int) {}
