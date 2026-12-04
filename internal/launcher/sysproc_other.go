//go:build !linux

package launcher

import "syscall"

// sysProcAttr returns a zero SysProcAttr on platforms where placing the
// process in its own process group is not supported via these fields.
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}
