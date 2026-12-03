package cmd

import (
	"fmt"
	"os"
)

// CmdAsyncLoad is `direnv async-load DIR PATH_TO_RC`, the worker that
// `direnv export --async` starts
var CmdAsyncLoad = &Cmd{
	Name:    "async-load",
	Desc:    "Loads an RC in the background for `direnv export --async`",
	Args:    []string{"DIR", "PATH_TO_RC"},
	Private: true,
	Action:  actionWithConfig(asyncLoadCommand),
}

// CmdAsyncWait is `direnv async-wait [--signal]`
var CmdAsyncWait = &Cmd{
	Name:    "async-wait",
	Desc:    "Waits until the load in DIRENV_LOADING has finished; with --signal, then sends SIGUSR1 to the parent process",
	Args:    []string{"[--signal]"},
	Private: true,
	Action:  actionWithConfig(asyncWaitCommand),
}

func asyncLoadCommand(env Env, args []string, config *Config) error {
	if len(args) < 3 {
		return fmt.Errorf("missing DIR or PATH_TO_RC argument")
	}
	dir, path := args[1], args[2]
	keepAsyncLock()

	res := asyncResult{}
	newEnv, err := config.EnvFromRC(path, env)
	if err != nil {
		res.Error = err.Error()
	}
	if newEnv != nil {
		// The shell that applies the diff records its own DIRENV_DIFF, as its
		// environment may have changed in the meantime
		diff := env.Diff(newEnv)
		delete(diff.Prev, DIRENV_DIFF)
		delete(diff.Next, DIRENV_DIFF)
		res.Diff = diff
	}
	return writeAsyncResult(dir, &res)
}

func asyncWaitCommand(env Env, args []string, config *Config) error {
	ignoreTerminalSignals()
	ppid := os.Getppid()
	if job := parseAsyncJob(env[DIRENV_LOADING]); job != nil && job.status(config) == asyncRunning {
		waitAsyncLock(job.file(config, asyncLockFile))
	}
	if len(args) > 1 && args[1] == "--signal" {
		notifyAsyncParent(ppid)
	}
	return nil
}
