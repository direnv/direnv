//go:build linux

package cmd

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

// openPTY returns the slave side of a new pseudo terminal.
func openPTY(t *testing.T) *os.File {
	t.Helper()

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pty available: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })

	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skipf("cannot unlock pty: %v", err)
	}
	n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skipf("cannot get pty number: %v", err)
	}

	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("cannot open pty slave: %v", err)
	}
	t.Cleanup(func() { _ = slave.Close() })

	return slave
}

// TestPrepareTTYRestoresLineDiscipline covers the fish case: a terminal left in
// the shell's line-editor mode has to become usable for a prompt, and then go
// back exactly as it was.
func TestPrepareTTYRestoresLineDiscipline(t *testing.T) {
	tty := openPTY(t)
	fd := int(tty.Fd())

	// Approximate the state fish leaves behind when its hook runs.
	raw, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	if err != nil {
		t.Fatalf("IoctlGetTermios: %v", err)
	}
	raw.Lflag &^= unix.ICANON | unix.ECHO | unix.ISIG | unix.IEXTEN
	raw.Iflag &^= unix.ICRNL
	if err := unix.IoctlSetTermios(fd, ioctlWriteTermios, raw); err != nil {
		t.Fatalf("IoctlSetTermios: %v", err)
	}

	before, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	if err != nil {
		t.Fatalf("IoctlGetTermios: %v", err)
	}

	restore := prepareTTY(tty)

	during, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	if err != nil {
		t.Fatalf("IoctlGetTermios: %v", err)
	}
	if during.Lflag&unix.ICANON == 0 {
		t.Error("ICANON not restored; a prompt would never see the end of a line")
	}
	if during.Lflag&unix.ECHO == 0 {
		t.Error("ECHO not restored; keystrokes would stay invisible")
	}
	if during.Lflag&unix.ISIG == 0 {
		t.Error("ISIG not restored; Ctrl-C would not interrupt")
	}
	if during.Iflag&unix.ICRNL == 0 {
		t.Error("ICRNL not restored; Enter would not terminate the read")
	}

	restore()

	after, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	if err != nil {
		t.Fatalf("IoctlGetTermios: %v", err)
	}
	if *after != *before {
		t.Errorf("terminal not restored:\n before %+v\n after  %+v", *before, *after)
	}
}
