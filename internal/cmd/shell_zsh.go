package cmd

import "strings"

// ZSH is a singleton instance of ZSH_T
type zsh struct{}

// Zsh adds support for the venerable Z shell.
var Zsh Shell = zsh{}

// The guard skips the hook when chpwd fires within a non-interactive
// shell or a subshell, e.g., from completion. It is inspired by zsh's
// Functions/Chpwd/chpwd_recent_dirs but does not skip a non-toplevel
// ZSH_EVAL_CONTEXT. See https://github.com/direnv/direnv/issues/1633 as to why.
//
// A Ctrl-C while direnv export runs reaches direnv, which then stops waiting
// for a slow load and prints the exports that record it.  Left alone, zsh
// would abandon the hook at that point and drop those exports, so
// _direnv_export notes the interrupt in a trap instead, applies the exports,
// and _direnv_hook passes the interrupt on to the shell once the user's own
// SIGINT handling is back in place.
//
// While an .envrc loads in the background, _direnv_loading_prompt puts
// DIRENV_LOADING_PROMPT in front of PS1 and removes it afterwards, wherever a
// command such as the activate script of a Python virtual environment has
// moved it.  _direnv_async_watch has zle watch a `direnv async-wait`
// process.  When that process exits, the load has
// finished, and _direnv_async_ready applies it and redraws the prompt without
// waiting for the next command.  It is a plain handler rather than a widget
// (zle -F -w), so that running it does not count as the last widget, which,
// for example, would make a later yank-pop fail.  As zle owns the terminal at
// that point, the messages of direnv are collected first.  If there are any,
// zle -I makes room for them above the prompt, which zle then draws anew; a
// zle reset-prompt after them would draw the prompt one line too high, over
// the last message.  Without messages, zle reset-prompt redraws the prompt in
// place.
const zshHook = `
_direnv_hook() {
  if [[ ! -o interactive || $ZSH_SUBSHELL -ne 0 ]]; then
    return
  fi
  local _direnv_sigint=0
  _direnv_export "$@"
  if (( _direnv_sigint )); then
    kill -INT $$
  fi
}
_direnv_export() {
  setopt localoptions localtraps
  local vars log out
  trap -- '_direnv_sigint=1' SIGINT
  if [[ ${1-} == zle ]]; then
    # The messages follow the exports behind a NUL byte
    out="$({ log="$({{.BashSelfPath}} export zsh --async=$$ 2>&1 >&3 3>&-)"; print -rn -- $'\0'"$log"; } 3>&1)"
    vars=${out%%$'\0'*}
    log=${out:${#vars}+1}
  else
    vars="$({{.BashSelfPath}} export zsh --async=$$)"
  fi
  trap -- '' SIGINT
  eval "$vars"
  trap - SIGINT
  _direnv_loading_prompt
  _direnv_async_watch
  if [[ ${1-} == zle ]]; then
    if [[ -n $log ]]; then
      zle -I
      print -ru2 -- "$log"
    else
      zle reset-prompt
    fi
  fi
}
_direnv_loading_prompt() {
  local prefix=${DIRENV_LOADING_PROMPT-'(direnv: loading) '}
  if [[ -n ${_direnv_prompt_prefix-} ]]; then
    PS1=${PS1/"$_direnv_prompt_prefix"/}
    typeset -g _direnv_prompt_prefix=
  fi
  if [[ -n ${DIRENV_LOADING-} && -n $prefix ]]; then
    PS1=$prefix$PS1
    typeset -g _direnv_prompt_prefix=$prefix
  fi
}
_direnv_async_watch() {
  if [[ -n ${_direnv_async_fd-} && ${DIRENV_LOADING-} != ${_direnv_async_job-} ]]; then
    zle -F $_direnv_async_fd 2>/dev/null
    exec {_direnv_async_fd}<&-
    typeset -g _direnv_async_fd=
  fi
  if [[ -z ${DIRENV_LOADING-} ]]; then
    typeset -g _direnv_async_job=
  elif [[ $DIRENV_LOADING != ${_direnv_async_job-} ]]; then
    typeset -g _direnv_async_job=$DIRENV_LOADING
    typeset -g _direnv_async_fd=
    exec {_direnv_async_fd}< <({{.BashSelfPath}} async-wait 2>/dev/null)
    zle -F $_direnv_async_fd _direnv_async_ready
  fi
}
_direnv_async_ready() {
  zle -F $_direnv_async_fd 2>/dev/null
  exec {_direnv_async_fd}<&-
  typeset -g _direnv_async_fd=
  _direnv_hook zle
}
typeset -ag precmd_functions
if (( ! ${precmd_functions[(I)_direnv_hook]} )); then
  precmd_functions=(_direnv_hook $precmd_functions)
fi
typeset -ag chpwd_functions
if (( ! ${chpwd_functions[(I)_direnv_hook]} )); then
  chpwd_functions=(_direnv_hook $chpwd_functions)
fi
`

func (sh zsh) Hook() (string, error) {
	return zshHook, nil
}

func (sh zsh) Export(e ShellExport) (string, error) {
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

func (sh zsh) Dump(env Env) (string, error) {
	var out strings.Builder
	for key, value := range env {
		out.WriteString(sh.export(key, value))
	}
	return out.String(), nil
}

func (sh zsh) export(key, value string) string {
	return "export " + sh.escape(key) + "=" + sh.escape(value) + ";"
}

func (sh zsh) unset(key string) string {
	return "unset " + sh.escape(key) + ";"
}

func (sh zsh) escape(str string) string {
	return BashEscape(str)
}
