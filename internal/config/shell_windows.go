//go:build windows

package config

// shellCommand returns the command line that runs the command through the
// given shell. When shellPath is empty, the documented default of the
// platform is used (cmd.exe on Windows). The shell of the login environment
// is never consulted. The command and its arguments are wrapped in one pair
// of double quotes that cmd.exe strips with /S /C, every cmd.exe
// metacharacter that lies outside a quoted region is escaped with a caret,
// and every argument is quoted with the rules of the C runtime argument
// parser, so that each argument reaches the command byte for byte.
func shellCommand(cmd string, args []string, shellPath string) []string {
	if shellPath == "" {
		shellPath = "cmd.exe"
	}

	return []string{shellPath, "/S", "/C", encodeWindowsCommandLine(cmd, args)}
}
