package cmd

import "syscall"

func execArgLimit() uint64 {
	var stack syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_STACK, &stack); err != nil {
		return 0
	}
	// Linux clamps a quarter of the soft stack limit between ARG_MAX
	// (128 KiB) and three quarters of _STK_LIM (8 MiB).
	return max(128<<10, min(uint64(stack.Cur)/4, 6<<20))
}
