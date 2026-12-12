package cmd

import (
	"os"
	"runtime"
	"strconv"
)

// watchStateTooLarge checks the environment after replacing the current
// watch state and diff. The encoded values are ASCII.
func watchStateTooLarge(env Env, watches, diff string) bool {
	switch runtime.GOOS {
	case "linux":
		// The per-string limit includes the name, '=', and the NUL.
		limit := 32 * os.Getpagesize()
		if len(DIRENV_WATCHES)+len(watches)+2 > limit || len(DIRENV_DIFF)+len(diff)+2 > limit {
			return true
		}
	case "windows":
		return len(watches) > 32767 || len(diff) > 32767
	}

	limit := execArgLimit()
	if limit == 0 {
		return false
	}
	// Leave one page for the executable and arguments of the next hook or dump.
	const overhead = 2 + strconv.IntSize/8 // '=', NUL, and one pointer
	size := uint64(os.Getpagesize())
	for name, value := range env {
		if name != DIRENV_WATCHES && name != DIRENV_DIFF {
			size += uint64(len(name) + len(value) + overhead)
		}
	}
	size += uint64(len(DIRENV_WATCHES) + len(watches) + overhead)
	if diff != "" {
		size += uint64(len(DIRENV_DIFF) + len(diff) + overhead)
	}
	return size > limit
}
