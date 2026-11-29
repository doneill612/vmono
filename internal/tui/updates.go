package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/doneill612/vmono/internal/selfupdate"
)

const (
	// updateTimeout bounds the check for a newer vmono.
	updateTimeout = 5 * time.Second
	// updateMaxAge is how long an answer is reused before asking again.
	updateMaxAge = 24 * time.Hour
)

// updateMsg delivers the latest release, or why it could not be found out.
type updateMsg struct {
	latest string
	err    error
}

// updateCheck is the state of the check for a newer vmono.
type updateCheck struct {
	// source returns the latest release; nil turns the check off.
	source func(context.Context) (string, error)
	// current is the running version.
	current string
	// newer is the release to offer, empty when there is none.
	newer string
	// failed reports that the latest release could not be found out.
	failed bool
}

// latestRelease asks for the latest release, from the cache when it is recent.
func latestRelease(ctx context.Context) (string, error) {
	return selfupdate.New().Cached(ctx, updateMaxAge)
}

// checkUpdates turns on the footer's update notice, comparing the releases
// source reports with the running version, current. Without it the TUI makes no
// request.
func (a *App) checkUpdates(current string, source func(context.Context) (string, error)) {
	a.updates = updateCheck{source: source, current: current}
}

// lookForUpdate runs the check in the background, so that nothing waits for the
// network.
func (a *App) lookForUpdate() tea.Cmd {
	source := a.updates.source
	if source == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
		defer cancel()
		latest, err := source(ctx)
		return updateMsg{latest, err}
	}
}

// receiveUpdate records the outcome of the check. A failure, such as having no
// connection, is only mentioned in the footer: nothing else depends on it.
func (a *App) receiveUpdate(m updateMsg) {
	a.updates.failed = m.err != nil
	a.updates.newer = ""
	if m.err == nil && selfupdate.Newer(m.latest, a.updates.current) {
		a.updates.newer = m.latest
	}
}

// updateStatus is what the footer says about updates, if anything.
func (a *App) updateStatus() footerStatus {
	switch {
	case a.updates.newer != "":
		short := "update " + a.updates.newer
		return footerStatus{styleTitle, []string{short + " available · vmono update", short}}
	case a.updates.failed:
		return footerStatus{styleDim, []string{"couldn't check for updates"}}
	default:
		return footerStatus{}
	}
}
