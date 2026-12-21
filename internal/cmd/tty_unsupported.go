//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package cmd

import "os"

// prepareTTY does nothing on platforms without termios.
func prepareTTY(f *os.File) (restore func()) {
	return func() {}
}
