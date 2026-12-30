package xdg

import "testing"

func TestXDGHome(t *testing.T) {
	for _, tc := range []struct {
		key      string
		dir      func(map[string]string, string) string
		fallback string
	}{
		{"XDG_CONFIG_HOME", ConfigDir, "/home/user/.config/app"},
		{"XDG_DATA_HOME", DataDir, "/home/user/.local/share/app"},
		{"XDG_CACHE_HOME", CacheDir, "/home/user/.cache/app"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			for _, test := range []struct{ value, home, want string }{
				{"relative/path", "/home/user", tc.fallback},
				{"../relative", "", ""},
				{"/custom", "/home/user", "/custom/app"},
			} {
				env := map[string]string{tc.key: test.value, "HOME": test.home}
				if got := tc.dir(env, "app"); got != test.want {
					t.Errorf("%s=%q HOME=%q: got %q, want %q", tc.key, test.value, test.home, got, test.want)
				}
			}
		})
	}
}
