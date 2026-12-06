package cmd

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestSomething(t *testing.T) {
	paths := eachDir("/foo/b//bar/")
	if len(paths) != 4 {
		t.Fail()
	}
	// TODO: fix me for windows
	if runtime.GOOS != "windows" {
		paths = eachDir("/")
		if len(paths) != 1 && paths[0] != "/" {
			t.Fail()
		}
	}
}

func TestAllowedWhitelistPrefix(t *testing.T) {
	base := t.TempDir()
	config := &Config{
		WhitelistPrefix: []string{filepath.Join(base, "work")},
		WhitelistExact:  map[string]bool{},
	}

	tests := []struct {
		path string
		want AllowStatus
	}{
		{filepath.Join(base, "work", ".envrc"), Allowed},
		{filepath.Join(base, "work", "project", ".envrc"), Allowed},
		{filepath.Join(base, "workshop", "project", ".envrc"), NotAllowed},
		{filepath.Join(base, "outside", ".envrc"), NotAllowed},
	}

	for _, tt := range tests {
		rc := &RC{
			path:      tt.path,
			allowPath: filepath.Join(base, "allow", "missing"),
			denyPath:  filepath.Join(base, "deny", "missing"),
			config:    config,
		}
		if got := rc.Allowed(); got != tt.want {
			t.Errorf("Allowed() for %s = %d, want %d", tt.path, got, tt.want)
		}
	}
}

func TestHasPathPrefix(t *testing.T) {
	sep := string(filepath.Separator)
	dir := sep + filepath.Join("home", "user", "work")

	tests := []struct {
		path   string
		prefix string
		want   bool
	}{
		{filepath.Join(dir, ".envrc"), dir, true},
		{filepath.Join(dir, ".envrc"), dir + sep, true},
		{filepath.Join(dir, "a", "b", ".envrc"), dir, true},
		{filepath.Join(dir, ".envrc"), filepath.Join(dir, ".envrc"), true},
		{dir + "shop" + sep + ".envrc", dir, false},
		{dir + "shop" + sep + ".envrc", dir + sep, false},
		{filepath.Join(dir, ".envrc"), sep, true},
	}

	for _, tt := range tests {
		if got := hasPathPrefix(tt.path, tt.prefix); got != tt.want {
			t.Errorf("hasPathPrefix(%q, %q) = %v, want %v", tt.path, tt.prefix, got, tt.want)
		}
	}
}
