//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package cmd

import (
	"os"

	"golang.org/x/sys/unix"
)

// prepareTTY makes the terminal usable by an interactive command spawned from
// the RC file, and returns a function that puts it back the way it was.
//
// A shell normally restores the terminal to its "shell modes" before handing
// it to a foreground job, but the direnv hook does not always run as one. fish
// is the notable case: its hook fires from a fish_prompt event, so the RC file
// inherits a terminal still configured for fish's own line editor, with
// ICANON, ECHO and ICRNL cleared. A command that prompts from there — nix
// asking whether to trust a substituter, an MFA token prompt — prints its
// question but never receives an answer: keystrokes are not echoed, and Enter
// arrives as a carriage return that never terminates the read.
//
// Only the flags a line-oriented read depends on are touched, so terminal
// settings the user chose deliberately (flow control, for example) survive.
func prepareTTY(f *os.File) (restore func()) {
	noop := func() {}
	fd := int(f.Fd())

	prev, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	if err != nil {
		// Not a terminal. Nothing to prepare.
		return noop
	}

	next := *prev
	next.Lflag |= unix.ICANON | unix.ECHO | unix.ECHOE | unix.ECHOK | unix.ECHOCTL | unix.ECHOKE | unix.ISIG | unix.IEXTEN
	next.Iflag |= unix.ICRNL

	if next == *prev {
		return noop
	}

	if err := unix.IoctlSetTermios(fd, ioctlWriteTermios, &next); err != nil {
		return noop
	}

	return func() {
		_ = unix.IoctlSetTermios(fd, ioctlWriteTermios, prev)
	}
}
