//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package cmd

func execArgLimit() uint64 {
	return 0
}
