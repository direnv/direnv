package cmd

import (
	"bufio"
	"errors"
	"io"
	"os"
)

// CmdCheckCR warns about carriage returns before Bash sources an envrc.
var CmdCheckCR = &Cmd{
	Name:    "check-cr",
	Desc:    "Warns if a file contains carriage returns",
	Args:    []string{"FILE", "[DISPLAY_PATH]"},
	Private: true,
	Action:  actionWithConfig(cmdCheckCR),
}

func cmdCheckCR(_ Env, args []string, config *Config) error {
	if len(args) < 2 || len(args) > 3 {
		return errors.New("expected one file to check for carriage returns")
	}

	// Reuse the process that logs the load rather than starting another
	// command for every file sourced by source_env.
	displayPath := args[1]
	if len(args) == 3 {
		displayPath = args[2]
		logStatus(config, "loading "+displayPath)
	}

	f, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	// Stop at the first CR without buffering an entire line.
	reader := bufio.NewReader(f)
	for {
		_, err := reader.ReadSlice('\r')
		switch err {
		case bufio.ErrBufferFull:
			continue
		case io.EOF:
			return nil
		case nil:
			logError(config, "warning: %s contains carriage returns that Bash may include in variable values. Use LF line endings.", displayPath)
			return nil
		default:
			return err
		}
	}
}
