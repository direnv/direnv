package cmd

import (
	"fmt"
	"strings"
)

type fish struct{}

// Fish adds support for the fish shell as a host
var Fish Shell = fish{}

// While an .envrc loads in the background, __direnv_loading_prompt wraps
// fish_mode_prompt to print DIRENV_LOADING_PROMPT in front of the prompt, and
// __direnv_async_watch starts a `direnv async-wait --signal` process.  When
// the load has finished, that process sends SIGUSR1, and __direnv_async_ready
// applies the load and redraws the prompt without waiting for the next
// command.  Like fish's __fish_echo, it prints the messages of the load below
// the command line and leaves room for the prompt to be redrawn below them.
// While a command runs, it leaves the load to the next prompt.
//
// Event handlers run without job control, so their jobs share the process
// group of fish, which gets the SIGINT of a Ctrl-C at the terminal too, and
// fish never hands the terminal to them.  While direnv waits for a load,
// __direnv_export_source therefore defines a SIGINT handler, which keeps fish
// from cancelling the event handler: direnv alone stops waiting and still
// prints the job for fish to source.  The handler erases itself when it runs,
// in case a cancelled export left it behind.  __direnv_async_watch starts the
// waiter with job control, in a process group of its own, so that a Ctrl-C at
// the prompt does not stop it.
const fishHook = `
    function __direnv_export_eval --on-event fish_prompt;
        set -g __direnv_at_prompt 1;
        __direnv_export;

        if test "$direnv_fish_mode" != "disable_arrow";
            function __direnv_cd_hook --on-variable PWD;
                if test "$direnv_fish_mode" = "eval_after_arrow";
                    set -g __direnv_export_again 0;
                else;
                    __direnv_export;
                end;
            end;
        end;
    end;

    function __direnv_export_eval_2 --on-event fish_preexec;
        set -e __direnv_at_prompt;

        if set -q __direnv_export_again;
            set -e __direnv_export_again;
            __direnv_export;
            echo;
        end;

        functions --erase __direnv_cd_hook;
    end;

    function __direnv_export;
        __direnv_export_source;
        __direnv_export_update;
    end;

    function __direnv_export_source;
        function __direnv_sigint --on-signal SIGINT;
            functions -e __direnv_sigint;
        end;
        "{{.SelfPath}}" export fish --async=$fish_pid | source;
        functions -e __direnv_sigint;
    end;

    function __direnv_export_update;
        __direnv_update_fish_complete_path;
        __direnv_loading_prompt;
        __direnv_async_watch;
    end;

    function __direnv_loading_prompt;
        set -l prefix '(direnv: loading) ';
        set -q DIRENV_LOADING_PROMPT; and set prefix "$DIRENV_LOADING_PROMPT";
        if set -q DIRENV_LOADING; and test -n "$prefix";
            set -g __direnv_prompt_prefix $prefix;
            if not functions -q __direnv_fish_mode_prompt;
                if functions -q fish_mode_prompt;
                    functions -c fish_mode_prompt __direnv_fish_mode_prompt;
                else;
                    function __direnv_fish_mode_prompt; end;
                    set -g __direnv_no_fish_mode_prompt 1;
                end;
                function fish_mode_prompt;
                    printf '%s' $__direnv_prompt_prefix (__direnv_fish_mode_prompt);
                end;
            end;
        else if functions -q __direnv_fish_mode_prompt;
            functions -e fish_mode_prompt;
            set -q __direnv_no_fish_mode_prompt;
            or functions -c __direnv_fish_mode_prompt fish_mode_prompt;
            functions -e __direnv_fish_mode_prompt;
            set -e __direnv_no_fish_mode_prompt;
            set -e __direnv_prompt_prefix;
        end;
    end;

    function __direnv_async_watch;
        if not set -q DIRENV_LOADING;
            set -e __direnv_async_job;
        else if test "$DIRENV_LOADING" != "$__direnv_async_job";
            set -g __direnv_async_job $DIRENV_LOADING;
            set -l mode interactive;
            status is-full-job-control; and set mode full;
            status is-no-job-control; and set mode none;
            status job-control full;
            "{{.SelfPath}}" async-wait --signal </dev/null >/dev/null 2>&1 &
            status job-control $mode;
            disown $last_pid 2>/dev/null;
        end;
    end;

    function __direnv_async_ready --on-signal SIGUSR1;
        set -q __direnv_at_prompt; or return;
        set -l messages (__direnv_export_source 2>&1);
        __direnv_export_update;
        if set -q messages[1];
            set -l line (commandline --line);
            string repeat -N -n (math (commandline | count) - $line + 1) \n >&2;
            printf '\e[J' >&2;
            printf '%s\n' $messages >&2;
            set -l above (math (count (fish_prompt)) + $line - 2);
            test $above -gt 0; and string repeat -N -n $above \n >&2;
        end;
        commandline -f repaint;
    end;

    function __direnv_update_fish_complete_path;
        set -l desired;
        for p in $fish_complete_path;
            contains -- $p $__direnv_fish_complete_paths;
            or set -a desired $p;
        end;

        set -l added;
        for dir in (string split ':' -- $XDG_DATA_DIRS);
            test -n "$dir"; or continue;
            # same normalisation as fish's share/config.fish, so contains matches its own entries
            set -l completions_dir (string replace -r '([^/])/$' '$1' -- $dir)/fish/vendor_completions.d;
            if test -d "$completions_dir"; and not contains -- $completions_dir $desired;
                set -a desired $completions_dir;
                set -a added $completions_dir;
            end;
        end;
        set -g __direnv_fish_complete_paths $added;

        # every assignment makes fish unload autoloaded completions (complete_invalidate_path)
        if test (count $desired) -ne (count $fish_complete_path); or test "$desired" != "$fish_complete_path";
            set -g fish_complete_path $desired;
        end;
    end;
`

func (sh fish) Hook() (string, error) {
	return fishHook, nil
}

func (sh fish) Export(e ShellExport) (string, error) {
	var out strings.Builder
	for key, value := range e {
		if value == nil {
			out.WriteString(sh.unset(key))
		} else {
			out.WriteString(sh.export(key, *value))
		}
	}
	return out.String(), nil
}

func (sh fish) Dump(env Env) (string, error) {
	var out strings.Builder
	for key, value := range env {
		out.WriteString(sh.export(key, value))
	}
	return out.String(), nil
}

func (sh fish) export(key, value string) string {
	if key == "PATH" {
		var command strings.Builder
		command.WriteString("set -x -g PATH")
		for path := range strings.SplitSeq(value, ":") {
			command.WriteString(" " + sh.escape(path))
		}
		return command.String() + ";"
	}
	return "set -x -g " + sh.escape(key) + " " + sh.escape(value) + ";"
}

func (sh fish) unset(key string) string {
	return "set -e -g " + sh.escape(key) + ";"
}

func (sh fish) escape(str string) string {
	in := []byte(str)
	var out strings.Builder
	out.Grow(len(in) + 2)
	out.WriteByte(SINGLE_QUOTE)
	i := 0
	l := len(in)

	hex := func(char byte) {
		fmt.Fprintf(&out, "'\\X%02x'", char)
	}

	backslash := func(char byte) {
		out.WriteByte(BACKSLASH)
		out.WriteByte(char)
	}

	escaped := func(str string) {
		out.WriteByte(SINGLE_QUOTE)
		out.WriteString(str)
		out.WriteByte(SINGLE_QUOTE)
	}

	literal := func(char byte) {
		out.WriteByte(char)
	}

	for i < l {
		char := in[i]
		switch {
		case char == TAB:
			escaped(`\t`)
		case char == LF:
			escaped(`\n`)
		case char == CR:
			escaped(`\r`)
		case char <= US:
			hex(char)
		case char == SINGLE_QUOTE:
			backslash(char)
		case char == BACKSLASH:
			backslash(char)
		case char <= TILDE:
			literal(char)
		case char == DEL:
			hex(char)
		default:
			hex(char)
		}
		i++
	}

	out.WriteByte(SINGLE_QUOTE)

	return out.String()
}
