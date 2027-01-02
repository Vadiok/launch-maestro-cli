package cli

import (
	"fmt"
	"os"
)

// BuildInfo carries the version information of the build. It is injected
// at build time through -ldflags into package main (see the Makefile),
// which passes it through to this package, so no package-level mutable
// state is needed here.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// VersionCmd reports the version of the build.
func VersionCmd(build BuildInfo) error {
	printVersion(build)

	return nil
}

func printVersion(build BuildInfo) {
	_, _ = fmt.Fprint(os.Stdout, "launch-maestro-cli ", build.Version, " (commit: ", build.Commit, ", built: ", build.Date, ")\n")
}
