package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/direnv/direnv/v2/gzenv"
)

func TestUpdate(t *testing.T) {
	times := NewFileTimes()
	_ = times.Update("file_times.go")
	if len(*times.list) != 1 {
		t.Error("Length of updated list not 1")
	}

	if !(*times.list)[0].Exists {
		t.Error("Existing file marked not existing")
	}
}

func TestUpdateSymlinkWithTrailingSeparator(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	linkTime := info.ModTime()
	if linkTime.Nanosecond() == 0 {
		t.Skip("filesystem did not give the link a fractional mtime")
	}
	targetTime := linkTime.Truncate(time.Second)
	if err := os.Chtimes(target, targetTime, targetTime); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, link + string(filepath.Separator), link + string(filepath.Separator) + "."} {
		watches := NewFileTimes()
		if err := watches.Update(path); err != nil {
			t.Fatalf("watch %q: %v", path, err)
		}
		if err := watches.Check(); err != nil {
			t.Errorf("unchanged %q: %v", path, err)
		}
	}
}

func TestUpdateParentFromLogicalWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	physical := filepath.Join(root, "physical", "project")
	logical := filepath.Join(root, "logical", "project")
	for _, dir := range []string{physical, filepath.Dir(logical)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(physical, logical); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	t.Chdir(physical)
	t.Setenv("PWD", logical)
	if cwd, err := os.Getwd(); err != nil || cwd != logical {
		t.Skipf("logical working directory unavailable: %s (%v)", cwd, err)
	}
	for i, dir := range []string{filepath.Dir(physical), filepath.Dir(logical)} {
		path := filepath.Join(dir, "watched")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(1_700_000_000, int64(i)*500_000_000)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	watches := NewFileTimes()
	if err := watches.Update(filepath.Join("..", "watched")); err != nil {
		t.Fatal(err)
	}
	if err := watches.Check(); err != nil {
		t.Fatalf("unchanged watch in logical working directory: %v", err)
	}
}

func TestFTJsons(t *testing.T) {
	ft := FileTime{Path: "something.txt", Modtime: time.Now().Unix(), Exists: true}
	marshalled, err := json.Marshal(ft)
	if err != nil {
		t.Error("FileTime failed to marshal:", err)
	}
	if bytes.NewBuffer(marshalled).String() == "{}" {
		t.Error(ft, "marshals as empty object")
	}

}

func TestRoundTrip(t *testing.T) {
	watches := NewFileTimes()
	_ = watches.Update("file_times.go")

	rtChk := NewFileTimes()
	_ = rtChk.Unmarshal(watches.Marshal())

	compareFTs(t, watches, rtChk, "length", func(ft FileTimes) any { return len(*ft.list) })
	compareFTs(t, watches, rtChk, "first path", func(ft FileTimes) any { return (*ft.list)[0].Path })
}

func TestUnmarshalReplacesWatchPrecision(t *testing.T) {
	precise := json.RawMessage(`[{"path":"watched","modtime":123,"exists":true,"modtime_nsec":0}]`)
	legacy := json.RawMessage(`[{"path":"watched","modtime":123,"exists":true}]`)
	watches := NewFileTimes()
	if err := watches.Unmarshal(gzenv.Marshal(precise)); err != nil {
		t.Fatal(err)
	}
	if len(*watches.list) != 1 || (*watches.list)[0].ModtimeNsec == nil || *(*watches.list)[0].ModtimeNsec != 0 {
		t.Fatal("exact zero fraction was not retained")
	}
	if err := watches.Unmarshal(gzenv.Marshal(legacy)); err != nil {
		t.Fatal(err)
	}
	if len(*watches.list) != 1 || (*watches.list)[0].ModtimeNsec != nil {
		t.Fatal("whole-second replacement retained a fraction")
	}
}

func compareFTs(t *testing.T, left, right FileTimes, desc string, compare func(ft FileTimes) (res any)) {
	lc, rc := compare(left), compare(right)
	if lc != rc {
		t.Error("FileTimes didn't round trip.",
			"Original", desc, "was:", lc,
			"RT", desc, "was:", rc)
	}
}

func TestCanonicalAdds(t *testing.T) {
	fts := NewFileTimes()
	_ = fts.NewTime("docs/../file_times.go", 0, true)
	_ = fts.NewTime("file_times.go", 0, true)
	if len(*fts.list) > 1 {
		t.Error("Double add of the same file")
	}
}

func TestCheckPasses(t *testing.T) {
	fts := NewFileTimes()
	_ = fts.Update("file_times.go")
	err := fts.Check()
	if err != nil {
		t.Error("Check that should pass fails with:", err)
	}
}

func TestCheckStale(t *testing.T) {
	fts := NewFileTimes()
	_ = fts.NewTime("file_times.go", 0, true)
	err := fts.Check()
	if err == nil {
		t.Error("Check that should fail because stale passes")
	}
}

func TestCheckAppeared(t *testing.T) {
	fts := NewFileTimes()
	_ = fts.NewTime("file_times.go", 0, false)
	err := fts.Check()
	if err == nil {
		t.Error("Check that should fail because appeared passes")
	}
}

func TestCheckGone(t *testing.T) {
	fts := NewFileTimes()
	_ = fts.NewTime("nosuchfileevarright.go", time.Now().Unix()+1000, true)
	err := fts.Check()
	if err == nil {
		t.Error("Check that should fail because gone passes")
	}
}

func TestWatchSubsecond(t *testing.T) {
	for _, tc := range []struct {
		watch      *Cmd
		initialNS  int64
		modifiedNS int64
	}{
		{CmdWatch, 0, 125_000_000},
		{CmdWatchDir, 125_000_000, 875_000_000},
	} {
		t.Run(tc.watch.Name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "watched")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			setMtime := func(nsec int64) time.Time {
				t.Helper()
				want := time.Unix(1_700_000_000, nsec)
				if err := os.Chtimes(path, want, want); err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				return info.ModTime()
			}
			initial := setMtime(tc.initialNS)

			arg := path
			if tc.watch == CmdWatchDir {
				arg = dir
			}
			out, err := os.CreateTemp(t.TempDir(), "export")
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			stdout := os.Stdout
			os.Stdout = out
			err = tc.watch.Action.Call(Env{}, []string{tc.watch.Name, "json", arg}, nil)
			os.Stdout = stdout
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(out.Name())
			if err != nil {
				t.Fatal(err)
			}
			var env Env
			if err := json.Unmarshal(data, &env); err != nil {
				t.Fatal(err)
			}
			watches := NewFileTimes()
			if err := watches.Unmarshal(env[DIRENV_WATCHES]); err != nil {
				t.Fatal(err)
			}
			if err := watches.Check(); err != nil {
				t.Fatalf("unchanged watches are stale: %v", err)
			}
			modified := setMtime(tc.modifiedNS)
			if initial.Equal(modified) && initial.Unix() == 1_700_000_000 {
				t.Skipf("filesystem recorded both mtimes as %v", initial)
			}
			if !initial.Equal(time.Unix(1_700_000_000, tc.initialNS)) ||
				!modified.Equal(time.Unix(1_700_000_000, tc.modifiedNS)) {
				t.Fatalf("filesystem did not record the requested mtimes: got %v and %v", initial, modified)
			}
			if err := watches.Check(); err == nil {
				t.Fatal("same-second mtime change was missed")
			}
		})
	}
}
