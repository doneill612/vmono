package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/doneill612/vmono/internal/buildinfo"
	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/selfupdate"
)

// updatedEnv is set for the vmono started again after an automatic update, to
// the release it installed. That process does not update again, so a release
// that misreports its version cannot start a loop.
const updatedEnv = "VMONO_AUTO_UPDATED"

// restart replaces this process with the binary at exe, given the same
// arguments. It is a variable so tests can keep it from happening.
var restart = restartProcess

// autoUpdate runs before the TUI opens. When auto_update is on and a newer
// release is due, it installs it, showing the progress on w, and starts vmono
// again, in which case it does not return.
//
// Only a release build run from a terminal updates itself: scripts and agents
// never have the binary replaced under them. It returns what the TUI should
// tell the user, if anything, and whether that is a failure. Nothing that goes
// wrong keeps the TUI from opening; the error is only for being told to
// terminate. Ctrl+C skips the update.
func autoUpdate(ctx context.Context, w io.Writer) (notice string, failed bool, err error) {
	if tag := os.Getenv(updatedEnv); tag != "" {
		// Harnesses launched from here must not inherit it.
		_ = os.Unsetenv(updatedEnv)
		return "updated to vmono " + tag, false, nil
	}
	// The TUI reports a config that does not load.
	cfg, cfgErr := config.Load()
	if cfgErr != nil || !cfg.AutoUpdate || !cfg.CheckForUpdates || !interactive() {
		return "", false, nil
	}
	u := newUpdater()
	if u.Method != buildinfo.MethodRelease || !selfupdate.Comparable(u.Current) || u.Exe == "" {
		return "", false, nil
	}

	terminated, stopTerm := signal.NotifyContext(ctx, syscall.SIGTERM)
	defer stopTerm()
	ctx, stop := signal.NotifyContext(terminated, os.Interrupt)
	defer stop()

	tag, installErr := installDue(ctx, u, w)
	switch {
	case terminated.Err() != nil:
		return "", false, errors.New("terminated during an automatic update")
	case tag == "":
		return "", false, nil
	case installErr != nil && ctx.Err() != nil:
		return "update to " + tag + " skipped", false, nil
	case installErr != nil:
		u.Failed(tag)
		return "auto-update to " + tag + " failed: " + installErr.Error(), true, nil
	}
	stop()
	stopTerm()
	_ = os.Setenv(updatedEnv, tag)
	if err := restart(u.Exe); err != nil {
		_ = os.Unsetenv(updatedEnv)
		return "updated to vmono " + tag + "; restart vmono to use it (" + err.Error() + ")", true, nil
	}
	return "", false, nil
}

// installDue looks for a release that is due and installs it. It returns the
// release it tried, "" when there was none, and why installing it failed. Not
// finding out, for lack of a connection or otherwise, counts as none: the TUI
// looks again and says so.
func installDue(ctx context.Context, u *selfupdate.Updater, w io.Writer) (string, error) {
	checking := newUpdateView(w, u.Exe)
	checking.waiting("checking for updates")
	checkCtx, cancel := context.WithTimeout(ctx, selfupdate.CheckTimeout)
	defer cancel()
	tag, err := u.Due(checkCtx)
	checking.clear()
	if err != nil || tag == "" {
		return "", nil
	}
	view := newUpdateView(w, u.Exe)
	view.hint = "ctrl+c skips this update"
	view.header(u.Current, tag)
	err = u.Install(ctx, tag, view.report)
	view.close()
	if err != nil {
		return tag, err
	}
	view.summary("installed", tag)
	return tag, nil
}
