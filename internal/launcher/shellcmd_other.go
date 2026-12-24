//go:build !windows

package launcher

import (
	"os/exec"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// applyShellCmdLine is a no-op on Unix: exec.Command already escapes the
// argv and the shell re-quotes the arguments with the POSIX quoting rules.
func applyShellCmdLine(_ *exec.Cmd, _ *config.Command) {}
