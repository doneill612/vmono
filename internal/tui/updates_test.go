package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/doneill612/vmono/internal/testutil"
)

// updateDriver starts the app with a check for updates, run as version current,
// that finds latest or fails with err.
func updateDriver(t *testing.T, current, latest string, err error) *driver {
	t.Helper()
	d := newDriver(t, testutil.NewEnv(t), "")
	d.app.checkUpdates(current, func(ctx context.Context) (string, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("the check has no time limit")
		}
		return latest, err
	})
	d.run(d.app.Init())
	return d
}

// topBar is the first line of what is on screen, without styling.
func topBar(d *driver) string {
	return ansi.Strip(strings.SplitN(d.view(), "\n", 2)[0])
}

func TestUpdateAvailableInTheTopBar(t *testing.T) {
	d := updateDriver(t, "0.3.0", "v0.4.0", nil)
	has := func(text string) {
		t.Helper()
		if bar := topBar(d); !strings.Contains(bar, text) {
			t.Errorf("top bar = %q, want %q", bar, text)
		}
	}
	has("update v0.4.0 available · vmono update")

	// It stays while the footer shows a notice, and on the usual narrow
	// terminal.
	d.send(flashMsg{text: "something happened"})
	d.has("something happened")
	has("update v0.4.0 available")
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	has("update v0.4.0")
}

func TestNoUpdateNoticeWhenCurrent(t *testing.T) {
	for _, current := range []string{"0.4.0", "0.5.0-rc.1", "v0.4.0-2-gabc1234"} {
		d := updateDriver(t, current, "v0.4.0", nil)
		d.lacks("update v0.4.0", "check for updates")
	}
}

// TestUpdateCheckFailsSoftly checks that being offline only changes the top
// bar, an 80 column one included.
func TestUpdateCheckFailsSoftly(t *testing.T) {
	d := updateDriver(t, "0.3.0", "", errors.New("dial tcp: network is unreachable"))
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	if bar := topBar(d); !strings.Contains(bar, "couldn't check for updates") {
		t.Errorf("top bar = %q", bar)
	}
	d.has("enter actions", "? help")
	d.lacks("unreachable")
	if d.quit || len(d.app.stack) != 1 || d.app.notice != "" {
		t.Errorf("a failed check disturbed the app: quit %v, stack %d, notice %q", d.quit, len(d.app.stack), d.app.notice)
	}
}

// TestNoUpdateCheckUnlessAskedFor pins that building an App, as these tests do,
// reaches no network.
func TestNoUpdateCheckUnlessAskedFor(t *testing.T) {
	d := newDriver(t, testutil.NewEnv(t), "")
	if d.app.lookForUpdate() != nil {
		t.Error("NewApp turned on the update check")
	}
}
