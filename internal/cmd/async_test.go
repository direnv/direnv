package cmd

import (
	"strings"
	"testing"
)

func TestParseExportArgs(t *testing.T) {
	cases := []struct {
		args   []string
		target string
		async  bool
		owner  string
	}{
		{[]string{"direnv export"}, "", false, ""},
		{[]string{"direnv export", "bash"}, "bash", false, ""},
		{[]string{"direnv export", "bash", "--async"}, "bash", true, ""},
		{[]string{"direnv export", "--async", "zsh"}, "zsh", true, ""},
		{[]string{"direnv export", "fish", "--async=1234"}, "fish", true, "1234"},
		{[]string{"direnv export", "-bash"}, "-bash", false, ""},
	}
	for _, tc := range cases {
		target, async, owner := parseExportArgs(tc.args)
		if target != tc.target || async != tc.async || owner != tc.owner {
			t.Errorf("parseExportArgs(%q) = %q, %v, %q; want %q, %v, %q",
				tc.args, target, async, owner, tc.target, tc.async, tc.owner)
		}
	}
}

func TestAsyncJobMarker(t *testing.T) {
	job := &asyncJob{
		ID:    strings.Repeat("ab", 16),
		Owner: "4321",
		Path:  "/home/user/project/.envrc",
		Times: "times",
		PID:   1234,
	}
	got := parseAsyncJob(job.marker())
	if got == nil || *got != *job {
		t.Fatalf("parseAsyncJob(marker()) = %+v; want %+v", got, job)
	}

	invalid := []string{
		"",
		"not gzenv",
		(&asyncJob{ID: "../../etc"}).marker(),
		(&asyncJob{ID: strings.Repeat("AB", 16)}).marker(),
		(&asyncJob{ID: "abc"}).marker(),
	}
	for _, marker := range invalid {
		if job := parseAsyncJob(marker); job != nil {
			t.Errorf("parseAsyncJob(%q) = %+v; want nil", marker, job)
		}
	}
}

func TestAsyncResultEnv(t *testing.T) {
	// The worker loaded on top of PATH=/bin
	startEnv := Env{"PATH": "/bin", "REMOVED": "x"}
	loadedEnv := Env{
		"PATH":         "/project/bin:/bin",
		"ADDED":        "1",
		DIRENV_FILE:    "/project/.envrc",
		DIRENV_DIR:     "-/project",
		DIRENV_WATCHES: "watches",
	}
	diff := startEnv.Diff(loadedEnv)

	// The user exported a variable while the load ran
	previousEnv := Env{"PATH": "/bin", "REMOVED": "x", "USER_VAR": "kept"}
	newEnv := asyncResultEnv(previousEnv, diff)

	for key, want := range map[string]string{
		"PATH":      "/project/bin:/bin",
		"ADDED":     "1",
		"USER_VAR":  "kept",
		DIRENV_FILE: "/project/.envrc",
	} {
		if newEnv[key] != want {
			t.Errorf("newEnv[%s] = %q; want %q", key, newEnv[key], want)
		}
	}
	if _, ok := newEnv["REMOVED"]; ok {
		t.Error("REMOVED is still set")
	}

	// Reverting the recorded diff must give back the environment of the
	// shell, including what the user changed during the load
	recorded, err := LoadEnvDiff(newEnv[DIRENV_DIFF])
	if err != nil {
		t.Fatal(err)
	}
	reverted := recorded.Reverse().Patch(newEnv)
	delete(reverted, DIRENV_DIFF)
	if diff := previousEnv.Diff(reverted); diff.Any() {
		t.Errorf("reverting the loaded env left a diff: %+v", diff)
	}
}

func TestUserRelPath(t *testing.T) {
	env := Env{"HOME": "/home/user"}
	cases := map[string]string{
		"/home/user/project/.envrc": "~/project/.envrc",
		"/home/user":                "~",
		"/home/username/x/.envrc":   "/home/username/x/.envrc",
		"/srv/project/.envrc":       "/srv/project/.envrc",
	}
	for path, want := range cases {
		if got := userRelPath(env, path); got != want {
			t.Errorf("userRelPath(%q) = %q; want %q", path, got, want)
		}
	}
	if got := userRelPath(Env{}, "/home/user/.envrc"); got != "/home/user/.envrc" {
		t.Errorf("userRelPath without HOME = %q", got)
	}
}
