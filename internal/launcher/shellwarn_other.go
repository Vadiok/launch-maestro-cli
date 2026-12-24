//go:build !windows

package launcher

import (
	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// warnPercentReferences is a no-op on Unix: the shell that runs a command
// there does not expand percent references.
func (l *Launcher) warnPercentReferences(_ *config.Command) {}
