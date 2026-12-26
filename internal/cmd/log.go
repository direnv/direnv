package cmd

import (
	"fmt"
	"log"
)

const (
	defaultLogFormat = "direnv: %s"
	errorColor       = "\033[31m"
	clearColor       = "\033[0m"
)

var debugging bool

func setupLogging(env Env) {
	log.SetFlags(0)
	log.SetPrefix("")
	if env.IsTrue(DIRENV_DEBUG) {
		debugging = true
		log.SetFlags(log.Ltime)
		log.SetPrefix("direnv: ")
	}
}

func formatLogMessage(msg string, a ...any) string {
	if len(a) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, a...)
}

func logError(c *Config, msg string, a ...any) {
	formatted := formatLogMessage(msg, a...)
	if c.LogColor {
		logMsg(errorColor+defaultLogFormat+clearColor, formatted)
	} else {
		logMsg(defaultLogFormat, formatted)
	}
}

func logStatus(c *Config, msg string, a ...any) {
	format := c.LogFormat
	if format == "" {
		return
	}
	formatted := formatLogMessage(msg, a...)
	if c.LogFilter != nil && !c.LogFilter.MatchString(formatted) {
		return
	}
	if c.LogColor {
		logMsg(clearColor+format, formatted)
	} else {
		logMsg(format, formatted)
	}
}

func logDebug(msg string, a ...any) {
	if !debugging {
		return
	}
	defer log.SetFlags(log.Flags())
	log.SetFlags(log.Flags() | log.Lshortfile)
	msg = fmt.Sprintf(msg, a...)
	_ = log.Output(2, msg)
}

func logMsg(format, msg string) {
	defer log.SetFlags(log.Flags())
	defer log.SetPrefix(log.Prefix())
	log.SetFlags(0)
	log.SetPrefix("")

	log.Print(fmt.Sprintf(format+"\n", msg))
}
