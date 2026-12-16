//go:build !linux

package cmd

import "fmt"

func sessionStamp(string) string { return "" }

func exportWithSession(*Config, string, Env, string, string) (Env, error) {
	return nil, fmt.Errorf("--session-cache currently requires Linux")
}
