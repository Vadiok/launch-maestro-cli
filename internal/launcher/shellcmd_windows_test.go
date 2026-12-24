//go:build windows

package launcher

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// TestApplyShellCmdLineSetsTheRawPayload checks that a shell-invoked command
// receives the payload of config.shellCommand verbatim, so that cmd.exe and
// the C runtime encoder are not escaped a second time by Go.
func TestApplyShellCmdLineSetsTheRawPayload(t *testing.T) {
	cmd := &config.Command{
		Name:  "app",
		Cmd:   "echo",
		Args:  []string{"hello world", "a&b"},
		Shell: true,
	}
	fullCmd := cmd.FullCommand()

	//nolint:gosec // The test only inspects the command, it never starts it.
	execCmd := exec.CommandContext(context.Background(), fullCmd[0])
	execCmd.SysProcAttr = sysProcAttr(false)

	applyShellCmdLine(execCmd, cmd)

	want := strings.Join(fullCmd, " ")
	if execCmd.SysProcAttr.CmdLine != want {
		t.Errorf("CmdLine: got %q, want %q", execCmd.SysProcAttr.CmdLine, want)
	}
}

// TestApplyShellCmdLineLeavesDirectCommandsAlone checks that a command that
// does not run through a shell keeps the argument escaping of Go.
func TestApplyShellCmdLineLeavesDirectCommandsAlone(t *testing.T) {
	cmd := &config.Command{
		Name: "app",
		Cmd:  "app",
		Args: []string{"hello world"},
	}

	//nolint:gosec // The test only inspects the command, it never starts it.
	execCmd := exec.CommandContext(context.Background(), cmd.Cmd)
	execCmd.SysProcAttr = sysProcAttr(false)

	applyShellCmdLine(execCmd, cmd)

	if execCmd.SysProcAttr.CmdLine != "" {
		t.Errorf("CmdLine: got %q, want an empty line", execCmd.SysProcAttr.CmdLine)
	}
}
