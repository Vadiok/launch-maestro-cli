package config

import "strings"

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
