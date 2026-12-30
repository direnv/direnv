package cmd

import (
	"fmt"
	"os"
	"runtime"
	"text/template"
)

// HookContext are the variables available during hook template evaluation
type HookContext struct {
	// SelfPath is the unescaped absolute path to direnv
	SelfPath string
}

// IsLinux reports whether the hook is being generated on Linux.
func (ctx HookContext) IsLinux() bool {
	return runtime.GOOS == "linux"
}

// BashSelfPath is SelfPath escaped for bash and zsh
func (ctx HookContext) BashSelfPath() string {
	return BashEscape(ctx.SelfPath)
}

// CmdHook is `direnv hook $0`
var CmdHook = &Cmd{
	Name:   "hook",
	Desc:   "Used to setup the shell hook",
	Args:   []string{"SHELL"},
	Action: actionWithConfig(cmdHookAction),
}

func cmdHookAction(_ Env, args []string, config *Config) (err error) {
	var target string

	if len(args) > 1 {
		target = args[1]
	}

	ctx := HookContext{config.SelfPath}

	shell := DetectShell(target)
	if shell == nil {
		return fmt.Errorf("unknown target shell '%s'", target)
	}

	hookStr, err := shell.Hook()
	if err != nil {
		return err
	}

	hookTemplate, err := template.New("hook").Parse(hookStr)
	if err != nil {
		return err
	}

	err = hookTemplate.Execute(os.Stdout, ctx)
	if err != nil {
		return err
	}

	return
}
