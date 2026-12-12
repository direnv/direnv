package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/direnv/direnv/v2/gzenv"
)

// FileTime represents a single recorded file status
type FileTime struct {
	Path    string `json:"path"`
	Modtime int64  `json:"modtime"`
	Exists  bool   `json:"exists"`
	// A nil fraction denotes a whole-second watch (legacy or watch-list).
	ModtimeNsec *int `json:"modtime_nsec,omitempty"`
}

// FileTimes represent a record of all the known files and times
type FileTimes struct {
	list *[]FileTime
}

// NewFileTimes creates a new empty FileTimes
func NewFileTimes() (times FileTimes) {
	list := make([]FileTime, 0)
	times.list = &list
	return
}

// Update gets the latest stats on the path and updates the record.
func (times *FileTimes) Update(path string) error {
	stat, err := getLatestStat(path)
	if os.IsNotExist(err) {
		return times.NewTime(path, 0, false)
	}
	if err != nil {
		return err
	}
	return times.newTimeFromStat(path, stat)
}

func (times *FileTimes) newTimeFromStat(path string, stat os.FileInfo) error {
	modtime := stat.ModTime()
	// Walk and paths through symlinks can describe a different object than
	// Check sees at the stored path. Preserve the original seconds and add
	// precision when both observations agree on those seconds.
	// Windows can report junctions as irregular entries.
	relativeParent := !filepath.IsAbs(path) && !filepath.IsLocal(path)
	if relativeParent || path != filepath.Clean(path) || stat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		canonicalPath, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		checked, err := getLatestStat(canonicalPath)
		if err != nil || checked.ModTime().Unix() != modtime.Unix() {
			return times.NewTime(canonicalPath, modtime.Unix(), true)
		}
		path, modtime = canonicalPath, checked.ModTime()
	}
	nsec := modtime.Nanosecond()
	return times.newTime(path, modtime.Unix(), &nsec, true)
}

// NewTime records a whole-second modification time and existence for path.
func (times *FileTimes) NewTime(path string, modtime int64, exists bool) error {
	return times.newTime(path, modtime, nil, exists)
}

func (times *FileTimes) newTime(path string, modtime int64, nsec *int, exists bool) (err error) {
	var time *FileTime

	path, err = filepath.Abs(path)
	if err != nil {
		return
	}

	path = filepath.Clean(path)

	for idx := range *(times.list) {
		if (*times.list)[idx].Path == path {
			time = &(*times.list)[idx]
			break
		}
	}
	if time == nil {
		newTimes := append(*times.list, FileTime{Path: path})
		times.list = &newTimes
		time = &((*times.list)[len(*times.list)-1])
	}

	time.Modtime = modtime
	time.ModtimeNsec = nsec
	time.Exists = exists

	return
}

type checkFailed struct {
	message string
}

func (err checkFailed) Error() string {
	return err.message
}

// Check validates all the recorded file times
func (times *FileTimes) Check() (err error) {
	if len(*times.list) == 0 {
		return checkFailed{"Times list is empty"}
	}
	for idx := range *times.list {
		err = (*times.list)[idx].Check()
		if err != nil {
			return
		}
	}
	return
}

// CheckOne compares notes between the given path and the recorded times
func (times *FileTimes) CheckOne(path string) (err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return
	}
	for idx := range *times.list {
		if time := (*times.list)[idx]; time.Path == path {
			err = time.Check()
			return
		}
	}
	return checkFailed{fmt.Sprintf("File %q is unknown", path)}
}

// Check verifies that the file is good and hasn't changed
func (times *FileTime) Check() (err error) {
	stat, err := getLatestStat(times.Path)

	switch {
	case os.IsNotExist(err):
		if times.Exists {
			logDebug("Stat Check: %s: gone", times.Path)
			return checkFailed{fmt.Sprintf("File %q is missing (Stat)", times.Path)}
		}
	case err != nil:
		logDebug("Stat Check: %s: ERR: %v", times.Path, err)
		return err
	case !times.Exists:
		logDebug("Check: %s: appeared", times.Path)
		return checkFailed{fmt.Sprintf("File %q newly created", times.Path)}
	default:
		modtime := stat.ModTime()
		recorded := time.Unix(times.Modtime, 0)
		if times.ModtimeNsec == nil {
			modtime = modtime.Truncate(time.Second)
		} else {
			recorded = time.Unix(times.Modtime, int64(*times.ModtimeNsec))
		}
		if !modtime.Equal(recorded) {
			logDebug("Check: %s: stale (stat: %v, lastcheck: %v)", times.Path, modtime, recorded)
			return checkFailed{fmt.Sprintf("File %q has changed", times.Path)}
		}
	}
	logDebug("Check: %s: up to date", times.Path)
	return nil
}

// Formatted shows the times in a user-friendly format.
func (times *FileTime) Formatted(relDir string) string {
	timeBytes, err := time.Unix(times.Modtime, 0).MarshalText()
	if err != nil {
		timeBytes = []byte("<<???>>")
	}
	path, err := filepath.Rel(relDir, times.Path)
	if err != nil {
		path = times.Path
	}
	return fmt.Sprintf("%q - %s", path, timeBytes)
}

// Marshal dumps the times into gzenv format
func (times *FileTimes) Marshal() string {
	return gzenv.Marshal(*times.list)
}

func (times *FileTimes) marshalForEnv(env Env) string {
	watches := times.Marshal()
	if watchStateTooLarge(env, watches, env[DIRENV_DIFF]) {
		if wholeSeconds, ok := times.marshalWholeSeconds(); ok {
			return wholeSeconds
		}
	}
	return watches
}

func (times *FileTimes) marshalWholeSeconds() (string, bool) {
	var list []FileTime
	for i, watch := range *times.list {
		if watch.ModtimeNsec != nil {
			if list == nil {
				list = slices.Clone(*times.list)
			}
			list[i].ModtimeNsec = nil
		}
	}
	if list == nil {
		return "", false
	}
	return gzenv.Marshal(list), true
}

// Unmarshal loads the watches back from gzenv
func (times *FileTimes) Unmarshal(from string) error {
	// Decode into fresh records so omitted fields do not inherit old values.
	var list []FileTime
	if err := gzenv.Unmarshal(from, &list); err != nil {
		return err
	}
	*times.list = list
	return nil
}

func getLatestStat(path string) (os.FileInfo, error) {
	// Check the examine-a-symlink case first:
	lstat, err := os.Lstat(path)
	if err != nil {
		logDebug("getLatestStat,Lstat: %s: error: %v", path, err)
		return nil, err
	}
	lstatModTime := lstat.ModTime()
	stat, err := os.Stat(path)
	if err != nil {
		logDebug("getLatestStat,Stat: %s: error: %v (Lstat time: %v)",
			path, err, lstatModTime)
		return nil, err
	}
	statModTime := stat.ModTime()

	if lstatModTime.After(statModTime) {
		logDebug("getLatestStat: %s: Lstat: %v, Stat: %v -> preferring Lstat",
			path, lstatModTime, statModTime)
		return lstat, nil
	}
	logDebug("getLatestStat: %s: Lstat: %v, Stat: %v -> preferring Stat",
		path, lstatModTime, statModTime)
	return stat, nil
}
