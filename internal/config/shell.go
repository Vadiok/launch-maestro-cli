package config

import (
	"os"
	"strings"
)

// joinShellArgs appends the quoted arguments to the raw command string that
// is passed to the shell. The command itself is not quoted, because it is a
// raw command string that may contain shell syntax such as pipes.
func joinShellArgs(cmd string, args []string, quote func(string) string) string {
	if len(args) == 0 {
		return cmd
	}

	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		quoted = append(quoted, quote(arg))
	}

	return cmd + " " + strings.Join(quoted, " ")
}

// windowsMetacharacters are the characters that cmd.exe treats as
// metacharacters outside a quoted region.
var windowsMetacharacters = []byte{'&', '|', '<', '>', '^', '\n'}

// isWindowsMetacharacter reports whether the byte is a metacharacter of
// cmd.exe outside a quoted region.
func isWindowsMetacharacter(char byte) bool {
	for _, m := range windowsMetacharacters {
		if char == m {
			return true
		}
	}

	return false
}

// encodeWindowsArgument encodes a single argument with the rules of the C
// runtime argument parser (CommandLineToArgvW), so that the program receives
// the argument byte for byte: the argument is wrapped in double quotes, a
// literal double quote inside it becomes \", and the backslashes in front of
// a double quote are doubled. An argument that contains no spaces, tabs or
// double quotes is returned unchanged, because it needs no quoting.
//
// An argument that carries a double quote is always quoted, even when it
// carries no space or tab: an unquoted double quote is stripped by the C
// runtime parser, and cmd.exe counts the quoted regions of the payload, so an
// unquoted quote would change both the argument and the escaping around it.
func encodeWindowsArgument(arg string) string {
	if len(arg) == 0 {
		return `""`
	}

	if !strings.ContainsAny(arg, " \t\"") {
		return arg
	}

	var builder strings.Builder
	builder.Grow(len(arg) + 4)
	builder.WriteByte('"')
	writeWindowsQuotedText(&builder, arg)
	builder.WriteByte('"')

	return builder.String()
}

// writeWindowsQuotedText writes the text with the rules of the C runtime
// argument parser: the backslashes in front of a double quote are doubled, a
// literal double quote becomes \", and the backslashes at the end of the text
// are doubled, so that they do not escape the closing quote.
func writeWindowsQuotedText(builder *strings.Builder, text string) {
	for index := 0; index < len(text); {
		backslashes := countLeadingBackslashes(text[index:])
		index += backslashes

		if index == len(text) {
			// Backslashes at the end of the text: they all escape the
			// closing quote of the C runtime.
			writeBackslashes(builder, backslashes*2)

			return
		}

		if text[index] == '"' {
			writeBackslashes(builder, backslashes*2)
			builder.WriteByte('\\')
			builder.WriteByte('"')
			index++

			continue
		}

		writeBackslashes(builder, backslashes)
		builder.WriteByte(text[index])
		index++
	}
}

// countLeadingBackslashes returns the number of backslashes at the start of
// the text.
func countLeadingBackslashes(text string) int {
	count := 0
	for count < len(text) && text[count] == '\\' {
		count++
	}

	return count
}

// writeBackslashes writes the given number of backslashes.
func writeBackslashes(builder *strings.Builder, count int) {
	for range count {
		builder.WriteByte('\\')
	}
}

// encodeWindowsCommandLine builds the payload that is handed to cmd.exe on
// Windows. It serves both parsers that read the command line: the program
// reads it with the rules of CommandLineToArgvW, and cmd.exe reads it first,
// to find the command and to look for metacharacters that would start a
// second command. The encoding escapes every cmd.exe metacharacter that lies
// outside a quoted region with a caret, and wraps the result in one pair of
// double quotes.
func encodeWindowsCommandLine(cmd string, args []string) string {
	inner := cmd
	for _, arg := range args {
		if inner != "" {
			inner += " "
		}
		inner += encodeWindowsArgument(arg)
	}

	var builder strings.Builder
	builder.Grow(len(inner) + 4)
	builder.WriteByte('"')

	inQuotes := false
	for index := 0; index < len(inner); {
		char := inner[index]
		if char == '"' {
			inQuotes = !inQuotes
			builder.WriteByte(char)
			index++

			continue
		}

		if !inQuotes && isWindowsMetacharacter(char) {
			builder.WriteByte('^')
		}
		builder.WriteByte(char)
		index++
	}

	builder.WriteByte('"')

	return builder.String()
}

// PercentReferences returns the percent references of an argument that refer
// to variables set in the given environment. A variable that is set to an
// empty value is reported as well, because cmd.exe expands the reference to
// the empty string all the same. A reference to a variable that is not set
// reaches cmd.exe unchanged, so it is not reported. The environment of the
// command takes precedence over the environment of the process.
func PercentReferences(arg string, env map[string]string) []string {
	var refs []string

	for index := 0; index < len(arg); {
		percent := strings.IndexByte(arg[index:], '%')
		if percent < 0 {
			break
		}
		index += percent

		end := strings.IndexByte(arg[index+1:], '%')
		if end < 0 {
			break
		}
		name := arg[index+1 : index+1+end]
		index += 1 + end + 1

		if name != "" {
			if _, ok := env[name]; ok {
				refs = append(refs, "%"+name+"%")
			} else if _, found := osLookupEnv(name); found {
				refs = append(refs, "%"+name+"%")
			}
		}
	}

	return refs
}

// osLookupEnv is a seaming point for os.LookupEnv so that the percent
// reference check can be tested without touching the process environment.
var osLookupEnv = os.LookupEnv
