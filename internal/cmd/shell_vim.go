package cmd

import (
	"errors"
	"strings"
)

type vim struct{}

// Vim adds support for vim. Not really a shell but it's handy.
var Vim Shell = vim{}

func (sh vim) Hook() (string, error) {
	return "", errors.New("this feature is not supported. Install the direnv.vim plugin instead")
}

func (sh vim) Export(e ShellExport) (string, error) {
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

func (sh vim) Dump(env Env) (string, error) {
	var out strings.Builder
	for key, value := range env {
		out.WriteString(sh.export(key, value))
	}
	return out.String(), nil
}

func (sh vim) export(key, value string) string {
	return "call setenv(" + sh.escapeKey(key) + "," + sh.escapeValue(value) + ")\n"
}

func (sh vim) unset(key string) string {
	return "call setenv(" + sh.escapeKey(key) + ",v:null)\n"
}

// TODO: support keys with special chars or fail
func (sh vim) escapeKey(str string) string {
	return sh.escapeValue(str)
}

// escapeValue returns a Vim script expression for str.
//
// Vim does not interpret backslash sequences in single-quoted strings and a
// string literal cannot span lines, so line breaks are spliced in from
// double-quoted "\n" and "\r" literals.
func (sh vim) escapeValue(str string) string {
	var out strings.Builder
	start := 0
	for i := 0; i < len(str); i++ {
		if str[i] != '\n' && str[i] != '\r' {
			continue
		}
		out.WriteString(sh.quote(str[start:i]))
		if str[i] == '\n' {
			out.WriteString(` . "\n" . `)
		} else {
			out.WriteString(` . "\r" . `)
		}
		start = i + 1
	}
	out.WriteString(sh.quote(str[start:]))
	return out.String()
}

func (sh vim) quote(str string) string {
	return "'" + strings.ReplaceAll(str, "'", "''") + "'"
}
