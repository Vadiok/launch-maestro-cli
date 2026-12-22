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
// a double quote are doubled. An argument that contains no spaces or tabs is
// returned unchanged, because it needs no quoting.
func encodeWindowsArgument(arg string) string {
	if len(arg) == 0 {
		return `""`
	}

	needsQuoting := false
	for _, char := range arg {
		if char == ' ' || char == '\t' {
			needsQuoting = true
			break
		}
	}
	if !needsQuoting {
		return arg
	}

	var builder strings.Builder
	builder.Grow(len(arg) + 4)
	builder.WriteByte('"')

	for index := 0; index < len(arg); {
		backslashes := 0
		for index < len(arg) && arg[index] == '\\' {
			backslashes++
			index++
		}

		if index == len(arg) {
			// Backslashes at the end of the argument: they all escape the
			// closing quote of the C runtime.
			for range backslashes {
				builder.WriteByte('\\')
				builder.WriteByte('\\')
			}
			break
		}

		if arg[index] == '"' {
			for range backslashes {
				builder.WriteByte('\\')
				builder.WriteByte('\\')
			}
			builder.WriteByte('\\')
			builder.WriteByte('"')
			index++
			continue
		}

		for range backslashes {
			builder.WriteByte('\\')
		}
		builder.WriteByte(arg[index])
		index++
	}

	builder.WriteByte('"')

	return builder.String()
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

// percentReferences returns the percent references of an argument that refer
// to variables set in the given environment. A reference to a variable that is
// not set reaches cmd.exe unchanged, so it is not reported. The environment of
// the command takes precedence over the environment of the process.
func percentReferences(arg string, env map[string]string) []string {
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

		if name == "" {
			continue
		}

		if _, ok := env[name]; ok {
			refs = append(refs, "%"+name+"%")
		} else if value, found := osLookupEnv(name); found && value != "" {
			refs = append(refs, "%"+name+"%")
		}
	}

	return refs
}

// osLookupEnv is a seaming point for os.LookupEnv so that the percent
// reference check can be tested without touching the process environment.
var osLookupEnv = os.LookupEnv
