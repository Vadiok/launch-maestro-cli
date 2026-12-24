//go:build windows

package launcher

import (
	"os/exec"
	"strings"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// applyShellCmdLine sets the raw command line of a shell-invoked command on
// Windows. Go would escape every argument with the rules of the C runtime
// and lose the cmd.exe wrapping, so the payload built by
// config.shellCommand is handed to the process verbatim: each argument
// reaches the command byte for byte.
func applyShellCmdLine(execCmd *exec.Cmd, cmd *config.Command) {
	if !cmd.Shell {
		return
	}
	fullCmd := cmd.FullCommand()
	if execCmd.SysProcAttr == nil {
		return
	}
	execCmd.SysProcAttr.CmdLine = strings.Join(fullCmd, " ")
}
