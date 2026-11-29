package tui

import (
	"context"
	"errors"
	"testing"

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

func TestUpdateAvailableInTheFooter(t *testing.T) {
	d := updateDriver(t, "0.3.0", "v0.4.0", nil)
	d.has("update v0.4.0 available · vmono update")

	// A notice covers it until the next key.
	d.send(flashMsg{text: "something happened"})
	d.has("something happened")
	d.lacks("update v0.4.0")
	d.key("down")
	d.has("update v0.4.0 available")
}

func TestNoUpdateNoticeWhenCurrent(t *testing.T) {
	for _, current := range []string{"0.4.0", "0.5.0-rc.1", "v0.4.0-2-gabc1234"} {
		d := updateDriver(t, current, "v0.4.0", nil)
		d.lacks("update v0.4.0", "check for updates")
	}
}

// TestUpdateCheckFailsSoftly checks that being offline only changes the footer.
func TestUpdateCheckFailsSoftly(t *testing.T) {
	d := updateDriver(t, "0.3.0", "", errors.New("dial tcp: network is unreachable"))
	d.has("couldn't check for updates", "enter actions")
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
