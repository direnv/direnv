// Package dotenv implements the parsing of the .env format.
//
// There is no formal definition of the format but it has been introduced by
// https://github.com/bkeepers/dotenv which is thus canonical.
package dotenv

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// LINE is the regexp matching a single line
const LINE = `
\A
\s*
(?:|#.*|          # comment line
(?:export\s+)?    # optional export
([\w\.]+)         # key
(?:\s*=\s*|:\s+?) # separator
(                 # optional value begin
  '(?:\'|[^'])*'  #   single quoted value
  |               #   or
  "(?:\"|[^"])*"  #   double quoted value
  |               #   or
  [^\s#\n]+       #   unquoted value
)?                # value end
\s*
(?:\#.*)?         # optional comment
)
\z
`

var linesRe = regexp.MustCompile(`[\r\n]+`)
var lineRe = regexp.MustCompile(
	regexp.MustCompile(`\s+`).ReplaceAllLiteralString(
		regexp.MustCompile(`\s+# .*`).ReplaceAllLiteralString(LINE, ""), ""))

// Parse reads a string in the .env format and returns a map of the extracted key=values.
//
// Ported from https://github.com/bkeepers/dotenv/blob/84f33f48107c492c3a99bd41c1059e7b4c1bb67a/lib/dotenv/parser.rb
func Parse(data string) (map[string]string, error) {
	var dotenv = make(map[string]string)
	var lines = linesRe.Split(data, -1)
	var inMultiline bool
	var multilineValue string
	var quoteChar byte

	for i := range lines {
		line := lines[i]

		// Continue collecting a multi-line value
		if inMultiline {
			multilineValue += "\n" + line

			// Check if this line completes the multi-line value
			if strings.HasSuffix(strings.TrimSpace(line), string(quoteChar)) {
				// Process the completed multi-line value
				match := lineRe.FindStringSubmatch(multilineValue)
				if len(match) > 1 && len(match[1]) > 0 {
					key := match[1]
					value := match[2]
					parseValue(key, value, dotenv)
				}
				inMultiline = false
			}
			continue
		}

		// Check for the beginning of a multi-line value, but not in a
		// comment line that happens to contain a quote
		if trimmed := strings.TrimLeft(line, " \t"); !strings.HasPrefix(trimmed, "#") &&
			(strings.Contains(line, "=") || strings.Contains(line, ":")) {
			sepIdx := strings.IndexAny(line, "=:")
			if sepIdx > 0 && sepIdx+1 < len(line) {
				// Extract the part after the separator
				afterSep := line[sepIdx+1:]
				trimmedAfterSep := strings.TrimLeft(afterSep, " \t")

				// Check if value starts with a quote
				if len(trimmedAfterSep) > 0 && (trimmedAfterSep[0] == '"' || trimmedAfterSep[0] == '\'') {
					// Start multi-line collection only if the opening
					// quote is not closed on the same line
					if unclosedQuote(trimmedAfterSep) {
						quoteChar = trimmedAfterSep[0]
						inMultiline = true
						multilineValue = line
						continue
					}
				}
			}
		}

		// Normal line processing
		if !lineRe.MatchString(line) {
			return nil, fmt.Errorf("invalid line: %s", line)
		}

		match := lineRe.FindStringSubmatch(line)
		// commented or empty line
		if len(match) == 0 {
			continue
		}
		if len(match[1]) == 0 {
			continue
		}

		key := match[1]
		value := match[2]

		parseValue(key, value, dotenv)
	}

	// If we end with an unclosed multi-line value, return an error
	if inMultiline {
		return nil, fmt.Errorf("unclosed quoted value in .env file")
	}

	return dotenv, nil
}

// MustParse works the same as Parse but panics on error
func MustParse(data string) map[string]string {
	env, err := Parse(data)
	if err != nil {
		panic(err)
	}
	return env
}

// unclosedQuote reports whether value, which starts with a quote, has no
// unescaped closing quote.
func unclosedQuote(value string) bool {
	quote := value[0]
	for i := 1; i < len(value); i++ {
		switch value[i] {
		case '\\':
			if i+1 < len(value) && value[i+1] == quote {
				i++
			}
		case quote:
			return false
		}
	}
	return true
}

func parseValue(key string, value string, dotenv map[string]string) {
	if len(value) <= 1 {
		dotenv[key] = value
		return
	}

	singleQuoted := false

	if value[0:1] == "'" && value[len(value)-1:] == "'" {
		// single-quoted string, do not expand
		singleQuoted = true
		value = value[1 : len(value)-1]
	} else if value[0:1] == `"` && value[len(value)-1:] == `"` {
		value = value[1 : len(value)-1]
		value = expandNewLines(value)
		value = unescapeCharacters(value)
	}

	if !singleQuoted {
		value = expandEnv(value, dotenv)
	}

	dotenv[key] = value
}

var escRe = regexp.MustCompile(`\\([^$])`)

func unescapeCharacters(value string) string {
	return escRe.ReplaceAllString(value, "$1")
}

func expandNewLines(value string) string {
	value = strings.ReplaceAll(value, "\\n", "\n")
	value = strings.ReplaceAll(value, "\\r", "\r")
	return value
}

func expandEnv(value string, dotenv map[string]string) string {
	lookup := func(key string) (string, bool) {
		if v, ok := dotenv[key]; ok {
			return v, true
		}
		v := os.Getenv(key)
		return v, v != ""
	}

	// Preserve os.Expand's handling of simple references and incomplete input.
	expander := func(name string) string {
		key, fallback, _ := strings.Cut(name, ":-")
		if v, ok := lookup(key); ok {
			return v
		}
		return fallback
	}

	// os.Expand stops at the first closing brace. Pair braces once so that
	// nested defaults can be scanned without re-reading or expanding values.
	ends := matchingBraces(value)
	var expanded strings.Builder
	var fallbackEnds []int
	start := 0
	for i := 0; i < len(value); i++ {
		switch {
		case len(fallbackEnds) > 0 && i == fallbackEnds[len(fallbackEnds)-1]:
			expanded.WriteString(os.Expand(value[start:i], expander))
			fallbackEnds = fallbackEnds[:len(fallbackEnds)-1]
		case strings.HasPrefix(value[i:], `\$`):
			expanded.WriteString(os.Expand(value[start:i], expander))
			expanded.WriteByte('$')
			i++
		case len(fallbackEnds) > 0 && isShellParameter(value[i:]):
			// Preserve literal defaults such as $5.00 and $$.
			expanded.WriteString(os.Expand(value[start:i], expander))
			expanded.WriteString(value[i : i+2])
			i++
		case strings.HasPrefix(value[i:], "$$"):
			i++ // os.Expand treats $$ as a single reference.
			continue
		case ends != nil && strings.HasPrefix(value[i:], "${"):
			end, ok := ends[i+1]
			if !ok {
				// Leave the incomplete suffix to os.Expand, except for escaped dollars.
				ends = nil
				continue
			}
			key, fallback, hasDefault := strings.Cut(value[i+2:end], ":-")
			if !hasDefault {
				i = end
				continue
			}
			expanded.WriteString(os.Expand(value[start:i], expander))
			if v, ok := lookup(key); ok {
				expanded.WriteString(v)
				i = end
			} else {
				fallbackEnds = append(fallbackEnds, end)
				i = end - len(fallback) - 1
			}
		default:
			continue
		}
		start = i + 1
	}
	expanded.WriteString(os.Expand(value[start:], expander))
	return expanded.String()
}

// os.Expand treats these as special shell parameters, not named variables.
func isShellParameter(s string) bool {
	return len(s) >= 2 && s[0] == '$' && strings.IndexByte("*#$@!?-0123456789", s[1]) >= 0
}

func matchingBraces(value string) map[int]int {
	if !strings.Contains(value, ":-") || !strings.Contains(value, "${") {
		return nil
	}

	ends := make(map[int]int)
	var opens []int
	for i, c := range value {
		switch c {
		case '{':
			opens = append(opens, i)
		case '}':
			if len(opens) > 0 {
				open := opens[len(opens)-1]
				opens = opens[:len(opens)-1]
				ends[open] = i
			}
		}
	}
	return ends
}
