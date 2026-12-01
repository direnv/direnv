package cmd

import (
	"strings"
	"testing"
)

func TestVimEscape(t *testing.T) {
	e := ShellExport{}
	e.Add("KEY", `it's`)
	e.Add("NEWLINE", "l1\nl2")
	e.Add("DQ", `a"b`)
	e.Add("BACKSLASH", `a\b`)
	e.Remove("GONE")

	out, err := Vim.Export(e)
	if err != nil {
		t.Fatal(err)
	}

	expected := []string{
		// A single quote is literal inside a double-quoted Vim string.
		`call setenv("KEY","it's")` + "\n",
		// "\n" is a NUL in the Vim string, which setenv() exports as a
		// real LF; a single-quoted \n sequence would arrive literally.
		`call setenv("NEWLINE","l1\nl2")` + "\n",
		`call setenv("DQ","a\"b")` + "\n",
		`call setenv("BACKSLASH","a\\b")` + "\n",
		`call setenv("GONE",v:null)` + "\n",
	}
	for _, want := range expected {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output, got:\n%s", want, out)
		}
	}
}
