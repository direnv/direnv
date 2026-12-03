package cmd

import (
	"fmt"
	"strings"
)

type bash struct{}

// Bash shell instance
var Bash Shell = bash{}

// While an .envrc loads in the background, _direnv_loading_prompt puts
// DIRENV_LOADING_PROMPT in front of PS1 and takes it away again afterwards.
// It removes the prefix wherever it is, since a command such as the activate
// script of a Python virtual environment may have put text in front of it.
//
// Without a SIGINT trap, Ctrl-C while direnv waits for async_timeout makes
// bash abandon PROMPT_COMMAND and run it again, which throws away the
// background load that direnv has just started and starts another one.  Bash
// 3.2 does the same with a trap that runs a command such as echo.  A trap that
// does nothing lets the hook go on with what direnv prints, so the hook puts
// one in place of any other trap while direnv runs.  A SIGINT that the shell
// ignores stays ignored, which direnv inherits.
const bashHook = `
_direnv_hook() {
  local previous_exit_status=$?;
  local previous_sigint_trap="$(trap -p SIGINT)";
  if [[ $previous_sigint_trap != "trap -- '' SIGINT" ]]; then
    trap -- : SIGINT;
  fi;
  vars="$({{.BashSelfPath}} export bash --async=$$)";
  trap -- '' SIGINT;
  eval "$vars";
  eval "${previous_sigint_trap:-trap - SIGINT}";
  _direnv_loading_prompt;
  return $previous_exit_status;
};
_direnv_loading_prompt() {
  local prefix=${DIRENV_LOADING_PROMPT-'(direnv: loading) '} ps1=${PS1-};
  if [[ -n ${_direnv_prompt_prefix-} ]]; then
    PS1=${ps1/"$_direnv_prompt_prefix"/};
    _direnv_prompt_prefix=;
  fi;
  if [[ -n ${DIRENV_LOADING-} && -n $prefix ]]; then
    PS1=$prefix${PS1-};
    _direnv_prompt_prefix=$prefix;
  fi;
};
if [[ ${BLE_VERSION-} ]] && (( _ble_version >= 400 )); then
  blehook PRECMD!="_direnv_hook"
elif [[ ";${PROMPT_COMMAND[*]:-};" != *";_direnv_hook;"* ]]; then
  if [[ "$(declare -p PROMPT_COMMAND 2>&1)" == "declare -a"* ]]; then
    PROMPT_COMMAND=(_direnv_hook "${PROMPT_COMMAND[@]}")
  else
    PROMPT_COMMAND="_direnv_hook${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
  fi
fi
`

func (sh bash) Hook() (string, error) {
	return bashHook, nil
}

func (sh bash) Export(e ShellExport) (string, error) {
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

func (sh bash) Dump(env Env) (string, error) {
	var out strings.Builder
	for key, value := range env {
		out.WriteString(sh.export(key, value))
	}
	return out.String(), nil
}

func (sh bash) export(key, value string) string {
	return "export " + sh.escape(key) + "=" + sh.escape(value) + ";"
}

func (sh bash) unset(key string) string {
	return "unset " + sh.escape(key) + ";"
}

func (sh bash) escape(str string) string {
	return BashEscape(str)
}

/*
 * Escaping
 */

// nolint
const (
	ACK               = 6
	TAB               = 9
	LF                = 10
	CR                = 13
	US                = 31
	SPACE             = 32
	AMPERSTAND        = 38
	SINGLE_QUOTE      = 39
	STAR              = 42
	PLUS              = 43
	NINE              = 57
	COLON             = 58
	EQUALS            = 61
	QUESTION          = 63
	UPPERCASE_Z       = 90
	OPEN_BRACKET      = 91
	BACKSLASH         = 92
	UNDERSCORE        = 95
	CLOSE_BRACKET     = 93
	BACKTICK          = 96
	LOWERCASE_Z       = 122
	OPEN_CURLY_BRACE  = 123
	CLOSE_CURLY_BRACE = 125
	TILDE             = 126
	DEL               = 127
)

// BashEscape escapes strings for safe use in Bash.
// Based on https://github.com/solidsnack/shell-escape/blob/master/Text/ShellEscape/Bash.hs
/*
A Bash escaped string. The strings are wrapped in @$\'...\'@ if any
bytes within them must be escaped; otherwise, they are left as is.
Newlines and other control characters are represented as ANSI escape
sequences. High bytes are represented as hex codes. Thus Bash escaped
strings will always fit on one line and never contain non-ASCII bytes.
*/
func BashEscape(str string) string {
	if str == "" {
		return "''"
	}
	in := []byte(str)
	var out strings.Builder
	out.Grow(len(in) + 4)
	i := 0
	l := len(in)
	escape := false

	hex := func(char byte) {
		escape = true
		fmt.Fprintf(&out, "\\x%02x", char)
	}

	backslash := func(char byte) {
		escape = true
		out.WriteByte(BACKSLASH)
		out.WriteByte(char)
	}

	escaped := func(str string) {
		escape = true
		out.WriteString(str)
	}

	quoted := func(char byte) {
		escape = true
		out.WriteByte(char)
	}

	literal := func(char byte) {
		out.WriteByte(char)
	}

	for i < l {
		char := in[i]
		switch {
		case char == ACK:
			hex(char)
		case char == TAB:
			escaped(`\t`)
		case char == LF:
			escaped(`\n`)
		case char == CR:
			escaped(`\r`)
		case char <= US:
			hex(char)
		case char <= AMPERSTAND:
			quoted(char)
		case char == SINGLE_QUOTE:
			backslash(char)
		case char <= PLUS:
			quoted(char)
		case char <= NINE:
			literal(char)
		case char <= QUESTION:
			quoted(char)
		case char <= UPPERCASE_Z:
			literal(char)
		case char == OPEN_BRACKET:
			quoted(char)
		case char == BACKSLASH:
			backslash(char)
		case char == UNDERSCORE:
			literal(char)
		case char <= CLOSE_BRACKET:
			quoted(char)
		case char <= BACKTICK:
			quoted(char)
		case char <= TILDE:
			quoted(char)
		case char == DEL:
			hex(char)
		default:
			hex(char)
		}
		i++
	}

	if escape {
		return "$'" + out.String() + "'"
	}

	return out.String()
}
