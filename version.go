// Package techlatam holds what every binary reports about its own build: the
// release version from the VERSION file and the commit it was built from.
// It sits at the repository root because go:embed cannot reach a parent folder.
package techlatam

import (
	_ "embed"
	"runtime/debug"
	"strings"
)

//go:embed VERSION
var versionFile string

// Version is the release, MAJOR.MINOR.PATCH, from the VERSION file.
var Version = strings.TrimSpace(versionFile)

// Commit is the short commit the binary was built from, read once at startup:
// "-dirty" when the checkout had uncommitted changes, "unknown" when the build
// carries no VCS stamp (go run, tests). Deploys build inside the git checkout,
// so Go stamps it without ldflags; -buildvcs=false would lose it.
var Commit = commitOf(debug.ReadBuildInfo())

// commitOf reads vcs.revision and vcs.modified from a build's info.
func commitOf(info *debug.BuildInfo, ok bool) string {
	if !ok {
		return "unknown"
	}
	var rev, dirty string
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision":
			rev = s.Value
		case s.Key == "vcs.modified" && s.Value == "true":
			dirty = "-dirty"
		}
	}
	if rev == "" {
		return "unknown"
	}
	return rev[:min(7, len(rev))] + dirty
}
