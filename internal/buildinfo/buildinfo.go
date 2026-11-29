// Package buildinfo reports which version of vmono is running.
package buildinfo

import "runtime/debug"

// version is the release version, stamped at link time by GoReleaser and the
// justfile:
//
//	-ldflags "-X github.com/doneill612/vmono/internal/buildinfo.version=v0.1.0"
//
// It stays empty for a plain `go build`.
var version = ""

// channel names how this binary was built. GoReleaser stamps it "release":
//
//	-ldflags "-X github.com/doneill612/vmono/internal/buildinfo.channel=release"
//
// Nothing else sets it, so a justfile build, which stamps only the version, is
// not mistaken for a release.
var channel = ""

// The values Method returns.
const (
	// MethodRelease is a binary from a GitHub release, such as one put in
	// place by install.sh or install.ps1.
	MethodRelease = "release"
	// MethodGoInstall is a binary built by `go install module@version`.
	MethodGoInstall = "go-install"
	// MethodSource is a binary built from a working tree.
	MethodSource = "source"
)

// Version returns the version of this build. A value stamped at link time
// wins. Without one, the module version recorded by the Go toolchain is used,
// which is how a binary installed with `go install .../cmd/vmono@v0.1.0`
// learns its own tag. A build from a working tree has neither, and reports
// "dev".
func Version() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return "dev"
}

// Method reports how this binary was built, one of the Method constants.
// Self-update uses it to avoid silently replacing a binary that something other
// than a release put in place.
func Method() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		info = nil
	}
	return method(channel, version, info)
}

// method is Method over explicit inputs; info is nil when the binary carries
// no build information.
//
// A `go install module@version` build is told apart from a build of a working
// tree by its VCS settings: the Go toolchain can give a working tree a module
// version too (a pseudo-version, from its commit), but only a build inside a
// repository records the revision it came from, which the module cache lacks.
func method(channel, version string, info *debug.BuildInfo) string {
	if channel == MethodRelease {
		return MethodRelease
	}
	if version != "" || info == nil {
		return MethodSource
	}
	if v := info.Main.Version; v == "" || v == "(devel)" {
		return MethodSource
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return MethodSource
		}
	}
	return MethodGoInstall
}
