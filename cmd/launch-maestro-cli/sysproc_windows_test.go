//go:build windows

package main

import "os/exec"

// setProcessGroupLeader is a no-op on Windows: there is no Setpgid.
func setProcessGroupLeader(*exec.Cmd) {}
