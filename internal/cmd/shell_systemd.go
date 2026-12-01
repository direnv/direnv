package cmd

import (
	"errors"
	"strings"
)

// systemdShell is not a real shell
type systemdShell struct{}

// Systemd is not really a shell but is useful to add support
// to systemd EnvironmentFile(https://0pointer.de/public/systemd-man/systemd.exec.html#EnvironmentFile=)
var Systemd Shell = systemdShell{}

func (sh systemdShell) Hook() (string, error) {
	return "", errors.New("this feature is not supported")
}

func (sh systemdShell) Export(e ShellExport) (string, error) {
	var out strings.Builder
	for key, value := range e {
		if value != nil {
			out.WriteString(sh.export(key, *value))
		}
	}
	return out.String(), nil
}

func (sh systemdShell) Dump(env Env) (string, error) {
	var out strings.Builder
	for key, value := range env {
		out.WriteString(sh.export(key, value))
	}
	return out.String(), nil
}

func cutEncapsulated(valueToTest, encapsulatingValue string) (cutValue string, wasEncapsulated bool) {
	withoutPrefix, startsWithEncapsulatingValue := strings.CutPrefix(valueToTest, encapsulatingValue)
	if startsWithEncapsulatingValue {
		withoutPrefixAndSuffix, endsWithEncapsulatingValue := strings.CutSuffix(withoutPrefix, encapsulatingValue)
		if endsWithEncapsulatingValue {
			return withoutPrefixAndSuffix, true
		}
	}
	return valueToTest, false
}

func sanitizeValue(value string) string {
	containSpecialChar := false
	specialCharacterList := []string{"\n", "\\", `"`, `'`}
	for _, specialChar := range specialCharacterList {
		if strings.ContainsAny(value, specialChar) {
			containSpecialChar = true
		}
	}

	sanitizedValue := value

	if containSpecialChar {
		// Since the value contains special characters it needs to be quoted.
		// The EnvironmentFile parser does not honor escapes inside single
		// quotes (neither \' nor doubled ''), so a value that looks already
		// wrapped in single quotes is emitted inside double quotes instead,
		// where \" is honored and the single quotes stay literal. The value
		// is emitted in full so its own enclosing quotes stay part of it.
		// See direnv/direnv#1677.
		_, encapsulatedBySingleQuotes := cutEncapsulated(value, `'`)

		if encapsulatedBySingleQuotes {
			sanitizedValue = `"` + strings.ReplaceAll(value, `"`, `\"`) + `"`
		} else {
			valueWithoutEncapsulation, encapsulatedByDoubleQuotes := cutEncapsulated(value, `"`)
			logDebug("encapsulated by double quotes : %v", encapsulatedByDoubleQuotes)
			sanitizedValue = `"` + strings.ReplaceAll(valueWithoutEncapsulation, `"`, `\"`) + `"`
		}
	}
	// if the value doesn't contains special characters then we don't touch it
	return sanitizedValue
}

func (sh systemdShell) export(key, value string) string {
	return key + "=" + sanitizeValue(value) + "\n"
}
