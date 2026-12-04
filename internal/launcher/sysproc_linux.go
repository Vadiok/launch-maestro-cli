//go:build linux

package launcher

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

// sysProcAttr returns SysProcAttr for a command.
// For detached commands it starts a new session (setsid): the process
// detaches from the controlling terminal, so it outlives the CLI and does
// not receive SIGHUP when the terminal is closed. Its stdio is redirected
// to /dev/null by the caller.
// For non-detached commands it places the process in its own process group,
// so the whole group can be killed on timeout or cancellation.
func sysProcAttr(detached bool) *syscall.SysProcAttr {
	if detached {
		return &syscall.SysProcAttr{
			Setsid: true,
		}
	}

	return &syscall.SysProcAttr{
		Setpgid: true,
		Pgid:    0,
	}
}

// killProcessGroup sends sig to every process in the process group of pid.
func killProcessGroup(pid int, sig syscall.Signal) error {
	return syscall.Kill(-pid, sig)
}

// processGone reports whether the process with pid no longer exists. A
// zombie (terminated but not yet reaped) counts as gone.
func processGone(pid int) bool {
	if err := syscall.Kill(pid, syscall.Signal(0)); err != nil {
		return errors.Is(err, syscall.ESRCH)
	}

	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}

	// Stat format: "pid (comm) state ...". The command name is wrapped in
	// parentheses, so locate the state field after the closing paren.
	closeParen := strings.LastIndex(string(data), ")")
	if closeParen < 0 {
		return false
	}
	fields := strings.Fields(string(data[closeParen+1:]))
	if len(fields) > 0 && fields[0] == "Z" {
		return true
	}

	return false
}
