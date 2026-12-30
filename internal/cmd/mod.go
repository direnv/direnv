package cmd

import (
	"errors"
	"fmt"
	"os"
)

var (
	bashPath string
	stdlib   string
	version  string
)

// Main is the main entrypoint to direnv
func Main(env Env, args []string, modBashPath string, modStdlib string, modVersion string) error {
	// We drop $PWD from caller since it can include symlinks, which will
	// break relative path access when finding .envrc or .env in a parent.
	_ = os.Unsetenv("PWD")

	setupLogging(env)
	bashPath = modBashPath
	stdlib = modStdlib
	version = modVersion

	err := CommandsDispatch(env, args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%sdirenv: error %v%s\n", errorColor, err, clearColor)
	}
	return err
}

const (
	exitMissingRC = 2
	exitBlockedRC = 3
)

type statusError struct {
	error
	status int
}

// ExitStatus returns the process status for a command result.
func ExitStatus(err error) int {
	if err == nil {
		return 0
	}
	var e *statusError
	if errors.As(err, &e) {
		return e.status
	}
	return 1
}
