package buildinfo

import (
	"runtime/debug"
	"testing"
)

// TestMethod covers each way a binary can be built.
func TestMethod(t *testing.T) {
	module := func(v string, settings ...debug.BuildSetting) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: v}, Settings: settings}
	}
	revision := debug.BuildSetting{Key: "vcs.revision", Value: "abc123"}
	tests := []struct {
		name             string
		channel, version string
		info             *debug.BuildInfo
		want             string
	}{
		{"goreleaser", "release", "0.4.0", module("(devel)"), MethodRelease},
		{"justfile", "", "v0.4.0-2-gabc123", module("(devel)"), MethodSource},
		{"go install", "", "", module("v0.4.0"), MethodGoInstall},
		{"go build in a repository", "", "", module("v0.4.1-0.20260101000000-abc123", revision), MethodSource},
		{"working tree without a version", "", "", module("(devel)"), MethodSource},
		{"no module version", "", "", module(""), MethodSource},
		{"no build information", "", "", nil, MethodSource},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := method(tt.channel, tt.version, tt.info); got != tt.want {
				t.Errorf("method() = %q, want %q", got, tt.want)
			}
		})
	}
}
