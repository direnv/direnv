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

func (sh vim) escapeKey(str string) string {
	return sh.escapeValue(str)
}

// Vim script single-quoted strings do not interpret escapes, so a newline
// emitted as the \n sequence arrives as the literal characters \ and n (and
// a real newline inside single quotes is a parse error). Double-quoted
// strings do: "\n" is a NUL in the Vim string, which setenv() exports as a
// real LF, and \" becomes a quote. See direnv/direnv#1676.
func (sh vim) escapeValue(str string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
	)
	return `"` + replacer.Replace(str) + `"`
}
