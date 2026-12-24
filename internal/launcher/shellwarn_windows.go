//go:build windows

package launcher

import (
	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// warnPercentReferences writes the pre-start warning for the percent
// references of the arguments: cmd.exe expands them, and no quoting prevents
// it. The run continues, so the warning names the argument position and the
// reference instead of refusing the command.
func (l *Launcher) warnPercentReferences(cmd *config.Command) {
	for _, warning := range percentReferenceWarnings(cmd) {
		l.log.Warn(warning)
	}
}
