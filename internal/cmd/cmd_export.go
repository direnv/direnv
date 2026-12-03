package cmd

import (
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
)

func supportedShellFormattedString() string {
	res := "["
	for k := range supportedShellList {
		res += k + ", "
	}
	res = strings.TrimSuffix(res, ", ")
	res += "]"
	return res
}

// CmdExport is `direnv export $0`
var CmdExport = &Cmd{
	Name: "export",
	Desc: `Loads an .envrc or .env and prints the diff in terms of exports.
  Supported SHELL values are: ` + supportedShellFormattedString() + `.
  With --async, a load that takes longer than async_timeout finishes in the
  background if async is enabled in direnv.toml.`,
	Args:    []string{"SHELL", "[--async[=OWNER]]"},
	Private: false,
	Action:  cmdWithWarnTimeout(actionWithConfig(exportCommand)),
}

// parseExportArgs returns the target shell and whether the caller can pick up
// a load that finishes in the background.  With --async=OWNER, the caller
// also names the shell it runs for, which the hooks do with the shell's PID.
// A target such as "-bash" from a login shell's $0 is not a flag.
func parseExportArgs(args []string) (target string, async bool, owner string) {
	for _, arg := range args[1:] {
		switch {
		case arg == "--async":
			async = true
		case strings.HasPrefix(arg, "--async="):
			async = true
			owner = strings.TrimPrefix(arg, "--async=")
		case target == "":
			target = arg
		}
	}
	return
}

func exportCommand(currentEnv Env, args []string, config *Config) (err error) {
	defer log.SetPrefix(log.Prefix())
	log.SetPrefix(log.Prefix() + "export:")
	logDebug("start")

	if currentEnv.IsTrue(DIRENV_DISABLE) {
		logDebug("direnv is disabled by environment variable")
		return nil
	}

	target, async, owner := parseExportArgs(args)

	shell := DetectShell(target)
	if shell == nil {
		return fmt.Errorf("unknown target shell '%s'", target)
	}

	// The marker of a background load belongs to the shell and not to the
	// loaded environment, so the work below uses a copy without it.  Diffs
	// against currentEnv then remove a stale marker from the shell.
	env := currentEnv.Copy()
	delete(env, DIRENV_LOADING)
	job := parseAsyncJob(currentEnv[DIRENV_LOADING])

	logDebug("loading RCs")
	loadedRC := config.LoadedRC()
	toLoad := findEnvUp(config.WorkDir, config.LoadDotenv)

	// Only a shell hook that passes --async picks up a job.  Other callers,
	// such as an editor started from that shell, load in the foreground and
	// leave the job alone.  So does a shell that inherited the job from the
	// shell that owns it, unless it waits for the same RC.
	if job != nil && async {
		owned := job.Owner == owner
		if job.Path == toLoad && job.unchanged() {
			switch job.status(config) {
			case asyncRunning:
				logDebug("still loading %s in the background", job.Path)
				return nil
			case asyncDone:
				logDebug("background load of %s finished", job.Path)
				return exportAsyncResult(shell, currentEnv, env, job, owned, config)
			case asyncLost:
				logDebug("background load of %s was lost, loading again", job.Path)
			}
		} else {
			logDebug("dropping the background load of %s", job.Path)
		}
		if owned {
			job.cancel(config)
		}
	}

	if loadedRC == nil && toLoad == "" && env[DIRENV_DIFF] == "" {
		return dropAsyncMarker(shell, currentEnv, env)
	}

	logDebug("updating RC")
	log.SetPrefix(log.Prefix() + "update:")

	logDebug("Determining action:")
	logDebug("toLoad: %#v", toLoad)
	logDebug("loadedRC: %#v", loadedRC)

	switch {
	case toLoad == "":
		logDebug("no RC found, unloading")
	case loadedRC == nil:
		logDebug("no RC (implies no DIRENV_DIFF),loading")
	case loadedRC.path != toLoad:
		logDebug("new RC, loading")
	case loadedRC.times.Check() != nil:
		logDebug("file changed, reloading")
	case env[DIRENV_REQUIRED] != "":
		// Force reload if required files were pending approval.
		// The approval status might have changed even if file times haven't.
		logDebug("required files pending, reloading")
	default:
		logDebug("no update needed")
		return dropAsyncMarker(shell, currentEnv, env)
	}

	var previousEnv, newEnv Env

	if previousEnv, err = config.Revert(env); err != nil {
		err = fmt.Errorf("Revert() failed: %w", err)
		logDebug("err: %v", err)
		return
	}

	if toLoad == "" {
		if diffStatus(env.Diff(previousEnv)) != "" {
			logStatus(config, "unloading")
		}
		newEnv = previousEnv.Copy()
		newEnv.CleanContext()
	} else {
		if async && config.Async && asyncSupported {
			if handled, asyncErr := exportAsync(shell, currentEnv, env, previousEnv, loadedRC, toLoad, owner, config); handled {
				return asyncErr
			}
		}

		newEnv, err = config.EnvFromRC(toLoad, previousEnv)
		if err != nil {
			logDebug("err: %v", err)
			// If loading fails, fall through and deliver a diff anyway,
			// but still exit with an error.  This prevents retrying on
			// every prompt.
		}
		if newEnv == nil {
			// unless of course, the error was in hashing and timestamp loading,
			// in which case we have to abort because we don't know what timestamp
			// to put in the diff!
			return
		}
	}

	if out := diffStatus(previousEnv.Diff(newEnv)); out != "" && !config.HideEnvDiff {
		logStatus(config, "export %s", out)
	}

	if diffErr := exportEnv(shell, currentEnv, newEnv); diffErr != nil {
		return diffErr
	}

	return
}

// exportEnv prints the shell code that turns currentEnv into newEnv
func exportEnv(shell Shell, currentEnv, newEnv Env) error {
	diffString, err := currentEnv.Diff(newEnv).ToShell(shell)
	if err != nil {
		return fmt.Errorf("ToShell() failed: %w", err)
	}
	logDebug("env diff %s", diffString)
	fmt.Print(diffString)
	return nil
}

// dropAsyncMarker removes a leftover DIRENV_LOADING from the shell when
// there is nothing else to export
func dropAsyncMarker(shell Shell, currentEnv, env Env) error {
	if _, ok := currentEnv[DIRENV_LOADING]; !ok {
		return nil
	}
	return exportEnv(shell, currentEnv, env)
}

// exportAsync starts loading toLoad in a worker and waits for up to
// async_timeout for it to finish.  Past that, it records the job in
// DIRENV_LOADING and returns, which gives the prompt back while the worker
// runs.  It reports false when the load has to run in the foreground instead.
func exportAsync(shell Shell, currentEnv, env, previousEnv Env, loadedRC *RC, toLoad, owner string, config *Config) (bool, error) {
	rc, err := RCFromPath(toLoad, config)
	if err != nil || rc.Allowed() != Allowed {
		// The foreground load reports the error or the blocked RC at once
		return false, nil
	}

	job, worker, err := startAsyncJob(config, rc, previousEnv, owner)
	if err != nil {
		logDebug("cannot load in the background: %v", err)
		return false, nil
	}

	if waitAsyncWorker(worker, config.AsyncTimeout) {
		if job.status(config) == asyncDone {
			return true, exportAsyncResult(shell, currentEnv, env, job, true, config)
		}
		logDebug("the worker exited without a result, loading in the foreground")
		job.replayLog(config)
		job.cancel(config)
		return false, nil
	}

	loadingEnv := previousEnv.Copy()
	loadingEnv.CleanContext()
	if loadedRC != nil && loadedRC.path == toLoad {
		// An RC that reloads keeps its environment until the new one is ready
		loadingEnv = env.Copy()
	}
	loadingEnv[DIRENV_LOADING] = job.marker()

	logStatus(config, "loading %s in the background", userRelPath(env, toLoad))
	return true, exportEnv(shell, currentEnv, loadingEnv)
}

// exportAsyncResult applies the result of a finished background load, as a
// foreground load would have.  The shell that owns the job then removes it.
func exportAsyncResult(shell Shell, currentEnv, env Env, job *asyncJob, owned bool, config *Config) error {
	job.replayLog(config)
	res, resErr := job.result(config)
	if owned {
		job.cancel(config)
	}

	previousEnv, err := config.Revert(env)
	if err != nil {
		return fmt.Errorf("Revert() failed: %w", err)
	}

	if resErr != nil || res.Diff == nil {
		// Drop the marker, so that the next prompt loads again
		if err := dropAsyncMarker(shell, currentEnv, env); err != nil {
			return err
		}
		if resErr != nil {
			return fmt.Errorf("background load failed: %w", resErr)
		}
		return errors.New(res.Error)
	}

	newEnv := asyncResultEnv(previousEnv, res.Diff)

	if out := diffStatus(previousEnv.Diff(newEnv)); out != "" && !config.HideEnvDiff {
		logStatus(config, "export %s", out)
	}

	if err := exportEnv(shell, currentEnv, newEnv); err != nil {
		return err
	}

	if res.Error != "" {
		return errors.New(res.Error)
	}
	return nil
}

// Return a string of +/-/~ indicators of an environment diff
func diffStatus(oldDiff *EnvDiff) string {
	if oldDiff.Any() {
		var out []string
		for key := range oldDiff.Prev {
			_, ok := oldDiff.Next[key]
			if !ok && !direnvKey(key) {
				out = append(out, "-"+key)
			}
		}

		for key := range oldDiff.Next {
			_, ok := oldDiff.Prev[key]
			if direnvKey(key) {
				continue
			}
			if ok {
				out = append(out, "~"+key)
			} else {
				out = append(out, "+"+key)
			}
		}

		sort.Strings(out)
		return strings.Join(out, " ")
	}
	return ""
}

func direnvKey(key string) bool {
	return strings.HasPrefix(key, "DIRENV_")
}
