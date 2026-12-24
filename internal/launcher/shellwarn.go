package launcher

import (
	"fmt"
	"path"
	"strings"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// percentReferenceWarningFormat is the format of the warning that reports an
// argument whose percent reference cmd.exe expands. The name of the command,
// the position of the argument (1-based) and the reference are the arguments
// of the format. The text of the argument is never part of the warning,
// because an argument may carry the value of the env map.
const percentReferenceWarningFormat = "command %q: argument %d contains the percent reference %q, which cmd.exe expands"

// percentReferenceWarnings returns the warnings for the percent references of
// the arguments of a command that runs through cmd.exe. No quoting prevents
// cmd.exe from expanding them, so they are reported before the command
// starts. An argument of a command that does not run through cmd.exe is not
// reported.
func percentReferenceWarnings(cmd *config.Command) []string {
	if !cmd.Shell || !usesCmdExe(cmd.ShellPath) {
		return nil
	}

	var warnings []string
	for index, arg := range cmd.Args {
		for _, reference := range config.PercentReferences(arg, cmd.Env) {
			warnings = append(warnings, fmt.Sprintf(percentReferenceWarningFormat, cmd.Name, index+1, reference))
		}
	}

	return warnings
}

// usesCmdExe reports whether the shell path names cmd.exe, the shell whose
// percent expansion the warning is about. An empty path means the documented
// default, which is cmd.exe.
func usesCmdExe(shellPath string) bool {
	if shellPath == "" {
		return true
	}

	base := strings.ToLower(path.Base(strings.ReplaceAll(shellPath, `\`, "/")))

	return base == "cmd" || base == "cmd.exe"
}
