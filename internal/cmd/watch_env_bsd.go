//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package cmd

import "syscall"

func execArgLimit() uint64 {
	limit, err := syscall.SysctlUint32("kern.argmax")
	if err != nil {
		return 0
	}
	return uint64(limit)
}
