package cmd

import (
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
  Supported SHELL values are: ` + supportedShellFormattedString(),
	Args:    []string{"SHELL", "[--session-cache DIR]"},
	Private: false,
	Action:  cmdWithWarnTimeout(actionWithConfig(exportCommand)),
}

func exportCommand(currentEnv Env, args []string, config *Config) (err error) {
	defer log.SetPrefix(log.Prefix())
	log.SetPrefix(log.Prefix() + "export:")
	logDebug("start")

	if currentEnv.IsTrue(DIRENV_DISABLE) {
		logDebug("direnv is disabled by environment variable")
		return nil
	}

	var target string

	if len(args) > 1 {
		target = args[1]
	}

	var cacheDir, cacheKey string
	if len(args) > 2 && args[2] == "--session-cache" {
		if len(args) != 4 || args[3] == "" {
			return fmt.Errorf("--session-cache requires a directory")
		}
		cacheDir, cacheKey = args[3], currentEnv["DIRENV_SESSION_KEY"]
		// Never forward the caller’s cache credential to the RC or include it in a diff.
		delete(currentEnv, "DIRENV_SESSION_KEY")
	}

	shell := DetectShell(target)
	if shell == nil {
		return fmt.Errorf("unknown target shell '%s'", target)
	}

	logDebug("loading RCs")
	loadedRC := config.LoadedRC()
	toLoad := findEnvUp(config.WorkDir, config.LoadDotenv)

	if loadedRC == nil && toLoad == "" && currentEnv[DIRENV_DIFF] == "" {
		return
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
	case currentEnv[DIRENV_REQUIRED] != "":
		// Force reload if required files were pending approval.
		// The approval status might have changed even if file times haven't.
		logDebug("required files pending, reloading")
	default:
		logDebug("no update needed")
		return
	}

	var previousEnv, newEnv Env

	if previousEnv, err = config.Revert(currentEnv); err != nil {
		err = fmt.Errorf("Revert() failed: %w", err)
		logDebug("err: %v", err)
		return
	}

	if toLoad == "" {
		if diffStatus(currentEnv.Diff(previousEnv)) != "" {
			logStatus(config, "unloading")
		}
		newEnv = previousEnv.Copy()
		newEnv.CleanContext()
	} else {
		if cacheDir == "" {
			newEnv, err = config.EnvFromRC(toLoad, previousEnv)
		} else {
			delete(previousEnv, "DIRENV_SESSION_KEY")
			newEnv, err = exportWithSession(config, toLoad, previousEnv, cacheDir, cacheKey)
		}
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

	diffString, diffErr := currentEnv.Diff(newEnv).ToShell(shell)
	if diffErr != nil {
		return fmt.Errorf("ToShell() failed: %w", diffErr)
	}
	logDebug("env diff %s", diffString)
	fmt.Print(diffString)

	return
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
