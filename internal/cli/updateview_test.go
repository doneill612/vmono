package cli

import (
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/selfupdate"
)

// TestUpdateOutput checks the lines `vmono update` prints where it cannot
// redraw them, as in CI: a header and one line per stage, with no escape codes.
func TestUpdateOutput(t *testing.T) {
	exe := fakeUpdate(t, "0.3.0", "release")
	t.Setenv("LC_ALL", "C")
	_, stderr, err := run(t, "update")
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	for _, want := range []string{
		"vmono  update - 0.3.0 -> v0.4.0\n",
		"  + download   vmono_",
		"  + verify     sha256 ",
		"  + install    " + exe + "\n",
		"  installed vmono v0.4.0\n",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("output lacks %q:\n%s", want, stderr)
		}
	}
	if strings.ContainsAny(stderr, "\x1b\r") {
		t.Errorf("output redraws or colors a non-terminal: %q", stderr)
	}
}

// TestUpdateViewLive checks what is drawn on a live terminal: the download's
// progress, a failed stage's mark, and the cursor given back.
func TestUpdateViewLive(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	var out strings.Builder
	v := newUpdateView(&out, "/opt/vmono")
	v.live = true
	v.header("0.3.0", "v0.4.0")
	downloading := selfupdate.Progress{Stage: selfupdate.StageDownload, Archive: "a.tar.gz"}
	v.report(downloading)
	downloading.Received, downloading.Total = 2<<20, 4<<20
	v.report(downloading)
	v.mu.Lock()
	v.draw()
	v.mu.Unlock()
	v.close()
	got := out.String()
	for _, want := range []string{
		"\x1b[?25l",
		"████████████░░░░░░░░░░░░   50%  2.0/4.0 MB",
		"✗ download",
		"\x1b[?25h",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q: %q", want, got)
		}
	}
}

func TestGlyphsFor(t *testing.T) {
	tests := []struct {
		name, goos string
		env        map[string]string
		ok         string
	}{
		{"UTF-8 locale", "linux", map[string]string{"LANG": "en_US.UTF-8"}, "✓"},
		{"LC_ALL wins", "linux", map[string]string{"LC_ALL": "C", "LANG": "en_US.UTF-8"}, "+"},
		{"no locale", "darwin", nil, "+"},
		{"old Windows console", "windows", nil, "+"},
		{"Windows Terminal", "windows", map[string]string{"WT_SESSION": "1"}, "✓"},
	}
	for _, tt := range tests {
		if got := glyphsFor(tt.goos, func(k string) string { return tt.env[k] }).ok; got != tt.ok {
			t.Errorf("%s: ok mark = %q, want %q", tt.name, got, tt.ok)
		}
	}
}

func TestDisplayPath(t *testing.T) {
	for _, tt := range []struct{ goos, path, want string }{
		{"linux", "/home/a/.local/bin/vmono", "~/.local/bin/vmono"},
		{"linux", "/home/ab/vmono", "/home/ab/vmono"},
		{"windows", "/home/a/vmono", "/home/a/vmono"},
	} {
		if got := displayPath(tt.goos, "/home/a", tt.path); got != tt.want {
			t.Errorf("displayPath(%s, %s) = %q, want %q", tt.goos, tt.path, got, tt.want)
		}
	}
}
