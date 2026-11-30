package cmd

import "testing"

func TestVimEscape(t *testing.T) {
	sh := vim{}
	assertEqual(t, `''`, sh.escapeValue(""))
	assertEqual(t, `'foo bar'`, sh.escapeValue("foo bar"))
	assertEqual(t, `'it''s'`, sh.escapeValue("it's"))
	// Vim does not interpret backslash sequences in single-quoted strings,
	// so a newline or carriage return must be spliced in from a double-quoted one.
	assertEqual(t, `'foo' . "\n" . 'bar'`, sh.escapeValue("foo\nbar"))
	assertEqual(t, `'foo' . "\r" . '' . "\n" . 'bar'`, sh.escapeValue("foo\r\nbar"))
	assertEqual(t, `'' . "\n" . ''`, sh.escapeValue("\n"))
	assertEqual(t, `'a''b' . "\n" . 'c'`, sh.escapeValue("a'b\nc"))
}

func TestVimExport(t *testing.T) {
	v := "one\ntwo"
	out, err := (vim{}).Export(ShellExport{"MULTI": &v, "GONE": nil})
	if err != nil {
		t.Fatal(err)
	}
	if out != "call setenv('MULTI','one' . \"\\n\" . 'two')\ncall setenv('GONE',v:null)\n" &&
		out != "call setenv('GONE',v:null)\ncall setenv('MULTI','one' . \"\\n\" . 'two')\n" {
		t.Errorf("unexpected output %q", out)
	}
}
