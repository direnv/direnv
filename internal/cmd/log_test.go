package cmd

import (
	"bytes"
	"errors"
	"log"
	"os"
	"regexp"
	"strings"
	"testing"
)

func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	prevFlags := log.Flags()
	prevPrefix := log.Prefix()
	log.SetOutput(&buf)
	log.SetFlags(0)
	log.SetPrefix("")
	defer func() {
		log.SetOutput(prev)
		log.SetFlags(prevFlags)
		log.SetPrefix(prevPrefix)
	}()
	fn()
	return buf.String()
}

func TestLogErrorColor(t *testing.T) {
	c := &Config{LogFormat: defaultLogFormat, LogColor: true}
	out := captureLog(t, func() { logError(c, "oops") })
	if !strings.Contains(out, errorColor) {
		t.Fatalf("expected red escape when LogColor=true, got %q", out)
	}
	if !strings.Contains(out, "direnv: oops") {
		t.Fatalf("expected message, got %q", out)
	}
	if !strings.Contains(out, clearColor) {
		t.Fatalf("expected clear escape when LogColor=true, got %q", out)
	}
}

func TestLogErrorNoColor(t *testing.T) {
	c := &Config{LogFormat: defaultLogFormat, LogColor: false}
	out := captureLog(t, func() { logError(c, "oops") })
	if strings.Contains(out, "\033[") {
		t.Fatalf("expected no escape codes when LogColor=false, got %q", out)
	}
	if strings.TrimSpace(out) != "direnv: oops" {
		t.Fatalf("unexpected output %q", out)
	}
}

func TestLogStatusColor(t *testing.T) {
	c := &Config{LogFormat: defaultLogFormat, LogColor: true}
	out := captureLog(t, func() { logStatus(c, "hello") })
	if !strings.HasPrefix(out, clearColor) {
		t.Fatalf("expected reset prefix when LogColor=true, got %q", out)
	}
	if !strings.Contains(out, "direnv: hello") {
		t.Fatalf("expected message, got %q", out)
	}
}

func TestLogStatusNoColor(t *testing.T) {
	c := &Config{LogFormat: defaultLogFormat, LogColor: false}
	out := captureLog(t, func() { logStatus(c, "hello") })
	if strings.Contains(out, "\033[") {
		t.Fatalf("expected no escape codes when LogColor=false, got %q", out)
	}
	if strings.TrimSpace(out) != "direnv: hello" {
		t.Fatalf("unexpected output %q", out)
	}
}

func TestLoadConfigLogColorRespectsTERM(t *testing.T) {
	tmp := t.TempDir()
	confDir := tmp + "/direnv"
	cacheDir := tmp + "/cache"
	dataDir := tmp + "/data"
	for _, d := range []string{confDir, cacheDir, dataDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	prevTERM := os.Getenv("TERM")
	t.Cleanup(func() { _ = os.Setenv("TERM", prevTERM) })

	env := Env{
		"DIRENV_CONFIG":  confDir,
		"XDG_CACHE_HOME": cacheDir,
		"XDG_DATA_HOME":  dataDir,
	}

	_ = os.Setenv("TERM", "xterm-256color")
	cfg, err := LoadConfig(env)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.LogColor {
		t.Fatalf("expected LogColor=true without toml when TERM is not dumb")
	}

	_ = os.Setenv("TERM", "dumb")
	cfg, err = LoadConfig(env)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogColor {
		t.Fatalf("expected LogColor=false when TERM=dumb")
	}

	if err := os.WriteFile(confDir+"/direnv.toml", []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Setenv("TERM", "xterm-256color")
	cfg, err = LoadConfig(env)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.LogColor {
		t.Fatalf("expected LogColor=true with toml when TERM is not dumb")
	}
}

func TestCmdLogPreservesPercentSigns(t *testing.T) {
	cases := []struct {
		name     string
		logType  string
		logColor bool
		message  string
		want     string
	}{
		{
			name:     "status percent-encoded path",
			logType:  "--status",
			logColor: false,
			message:  "loading ~/my%20project/.envrc",
			want:     "direnv: loading ~/my%20project/.envrc\n",
		},
		{
			name:     "status percent verb",
			logType:  "-status",
			logColor: false,
			message:  "progress 50% done (%s)",
			want:     "direnv: progress 50% done (%s)\n",
		},
		{
			name:     "status with color",
			logType:  "--status",
			logColor: true,
			message:  "loading https://example.com/foo%20bar.sh",
			want:     clearColor + "direnv: loading https://example.com/foo%20bar.sh\n",
		},
		{
			name:     "error percent verb",
			logType:  "--error",
			logColor: false,
			message:  "failed 100%: %s %d",
			want:     "direnv: failed 100%: %s %d\n",
		},
		{
			name:     "error with color",
			logType:  "-error",
			logColor: true,
			message:  "failed 100%: %s",
			want:     errorColor + "direnv: failed 100%: %s" + clearColor + "\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Config{LogFormat: defaultLogFormat, LogColor: tc.logColor}
			var err error
			out := captureLog(t, func() {
				err = cmdLog(nil, []string{"direnv log", tc.logType, tc.message}, c)
			})
			if err != nil {
				t.Fatalf("cmdLog returned error: %v", err)
			}
			if out != tc.want {
				t.Fatalf("got %q, want %q", out, tc.want)
			}
		})
	}
}

func TestLogFormatEscapedPercentNotDoubleFormatted(t *testing.T) {
	c := &Config{
		LogFormat: "[100%%] direnv: %s",
		LogColor:  false,
	}

	out := captureLog(t, func() {
		logStatus(c, "export %s", "+FOO")
	})
	want := "[100%] direnv: export +FOO\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}

	out = captureLog(t, func() {
		logStatus(c, "%s", "loading ~/my%20project/.envrc")
	})
	want = "[100%] direnv: loading ~/my%20project/.envrc\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestLogStatusFilterMatchesFormattedMessage(t *testing.T) {
	c := &Config{
		LogFormat: defaultLogFormat,
		LogFilter: regexp.MustCompile(`^export \+FOO`),
		LogColor:  false,
	}

	matched := captureLog(t, func() {
		logStatus(c, "export %s", "+FOO +BAR")
	})
	want := "direnv: export +FOO +BAR\n"
	if matched != want {
		t.Fatalf("expected matching formatted status to be logged: got %q, want %q", matched, want)
	}

	filtered := captureLog(t, func() {
		logStatus(c, "export %s", "+BAZ")
	})
	if filtered != "" {
		t.Fatalf("expected non-matching formatted status to be filtered out, got %q", filtered)
	}
}

func TestLogErrorLiteralAndFormattedPercent(t *testing.T) {
	c := &Config{LogFormat: defaultLogFormat, LogColor: false}

	out := captureLog(t, func() {
		logError(c, "%s", "progress 50% failed")
	})
	want := "direnv: progress 50% failed\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}

	out = captureLog(t, func() {
		logError(c, "invalid value: %v", errors.New(`bad "%s"`))
	})
	want = "direnv: invalid value: bad \"%s\"\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestLoadConfigInvalidWarnTimeoutWithPercent(t *testing.T) {
	tmp := t.TempDir()
	confDir := tmp + "/direnv"
	cacheDir := tmp + "/cache"
	dataDir := tmp + "/data"
	for _, d := range []string{confDir, cacheDir, dataDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	prevTERM := os.Getenv("TERM")
	t.Cleanup(func() { _ = os.Setenv("TERM", prevTERM) })
	_ = os.Setenv("TERM", "dumb")

	env := Env{
		"DIRENV_CONFIG":       confDir,
		"XDG_CACHE_HOME":      cacheDir,
		"XDG_DATA_HOME":       dataDir,
		"DIRENV_WARN_TIMEOUT": "%s",
	}

	out := captureLog(t, func() {
		if _, err := LoadConfig(env); err != nil {
			t.Fatalf("LoadConfig returned error: %v", err)
		}
	})
	if strings.Contains(out, "%!") {
		t.Fatalf("unexpected fmt error marker in log output: %q", out)
	}
	if !strings.Contains(out, `"%s"`) {
		t.Fatalf("expected literal %%s in log output, got %q", out)
	}
}
