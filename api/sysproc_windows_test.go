//go:build windows

package api

import "os/exec"

// setProcessGroupLeader is a no-op on Windows: there is no Setpgid.
func setProcessGroupLeader(*exec.Cmd) {}

// killTestProcessForTest is a no-op on Windows: there is no kill by pid.
func killTestProcessForTest(int) {}
