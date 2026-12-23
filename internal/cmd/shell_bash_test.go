package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
	"text/template"
)

// TestBashHookRegistration checks that the hook installs _direnv_hook into the
// right place for each supported bash prompt mechanism, and that re-sourcing
// the hook is idempotent (it must not register _direnv_hook twice).
func TestBashHookRegistration(t *testing.T) {
	shellPath, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}

	tmpl, err := template.New("hook").Parse(bashHook)
	if err != nil {
		t.Fatal(err)
	}
	var hook bytes.Buffer
	if err := tmpl.Execute(&hook, HookContext{SelfPath: "__direnv_export"}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		setup  string
		probe  string
		expect string
	}{
		{
			// bash-preexec (https://github.com/rcaloras/bash-preexec) owns the
			// prompt lifecycle through precmd_functions, so the hook must plug
			// in there rather than into PROMPT_COMMAND.
			name:   "bash-preexec",
			setup:  "bash_preexec_imported=1; precmd_functions=(existing_fn)",
			probe:  `printf '%s' "${precmd_functions[*]}"`,
			expect: "_direnv_hook existing_fn",
		},
		{
			name:   "prompt_command_array",
			setup:  "declare -a PROMPT_COMMAND=(existing_cmd)",
			probe:  `printf '%s' "${PROMPT_COMMAND[*]}"`,
			expect: "_direnv_hook existing_cmd",
		},
		{
			name:   "prompt_command_string",
			setup:  `PROMPT_COMMAND="existing_cmd"`,
			probe:  `printf '%s' "$PROMPT_COMMAND"`,
			expect: "_direnv_hook;existing_cmd",
		},
		// A string PROMPT_COMMAND holds several commands separated by ";" or
		// by a newline. When _direnv_hook is already present but delimited by
		// a newline, the idempotency check must still find it; the old
		// ";"-only check missed it and re-registered the hook on every source.
		{
			name:   "prompt_command_string_newline_delimited",
			setup:  `PROMPT_COMMAND=$'history -a\n_direnv_hook'`,
			probe:  `printf '%s' "$PROMPT_COMMAND"`,
			expect: "history -a\n_direnv_hook",
		},
		// _direnv_hook appearing only as an argument is not a registration,
		// so the hook must still be installed (the check keys off command
		// separators, not any whitespace).
		{
			name:   "prompt_command_string_hook_as_argument",
			setup:  `PROMPT_COMMAND="echo _direnv_hook"`,
			probe:  `printf '%s' "$PROMPT_COMMAND"`,
			expect: "_direnv_hook;echo _direnv_hook",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Source the hook twice: the second pass proves idempotency.
			script := tc.setup + "\n" + hook.String() + "\n" + hook.String() + "\n" + tc.probe + "\n"

			command := exec.Command(shellPath, "--noprofile", "--norc", "-c", script)
			command.Env = append(os.Environ(), "BASH_ENV=", "ENV=")
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("hook failed: %v\n%s", err, output)
			}
			if got := string(output); got != tc.expect {
				t.Errorf("registration mismatch\n got: %q\nwant: %q", got, tc.expect)
			}
		})
	}
}
