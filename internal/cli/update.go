package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/doneill612/vmono/internal/buildinfo"
	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/selfupdate"
)

// checkTimeout bounds finding out which release to compare with.
const checkTimeout = 30 * time.Second

// newUpdater builds the Updater `vmono update` works through. It is a variable
// so tests can keep the command from replacing the test binary.
var newUpdater = selfupdate.New

// updateResult is the JSON `vmono update` prints when it was not only
// checking.
type updateResult struct {
	selfupdate.Status
	// Updated reports that the binary was replaced.
	Updated bool `json:"updated"`
	// Path is the binary that was replaced.
	Path string `json:"path,omitempty"`
}

// newUpdateCmd builds `vmono update`.
func newUpdateCmd() *cobra.Command {
	var check, force, asJSON bool
	var auto string
	cmd := &cobra.Command{
		Use:   "update [VERSION] [--check] [--force] [--json] [--auto on|off]",
		Short: "Update vmono itself to the latest release, or to the one named",
		Long: `Download a release of vmono, verify it against the release's checksums.txt, and
replace the running binary with it. Without VERSION that is the latest release,
and nothing happens unless it is newer. Naming a VERSION, such as v0.2.0,
installs exactly that one, older or prerelease ones included.

--check only reports what is available, and succeeds whether or not that is an
update; with --json, read update_available.

A binary built from source or by go install is left alone unless --force is
given. Releases come from VMONO_DOWNLOAD_BASE when it is set.

--auto turns auto-update on or off, without updating now. It is off by default.
When it is on, a release build installs a newer release as the TUI starts.
Other commands never update vmono.

To bring a session's branches up to date, see ` + "`vmono session update`" + `.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("auto") {
				if len(args) > 0 {
					return errors.New("--auto changes a setting and takes no VERSION")
				}
				return setAutoUpdate(cmd, auto)
			}
			want := ""
			if len(args) > 0 {
				want = args[0]
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			u := newUpdater()
			checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
			defer cancel()
			status, err := u.Check(checkCtx, want)
			if err != nil {
				return fmt.Errorf("check for updates: %w", err)
			}

			out := cmd.OutOrStdout()
			if check {
				if asJSON {
					return printJSON(out, status)
				}
				printStatus(out, status, want)
				return nil
			}

			res := updateResult{Status: status}
			// Only --force replaces a build that is not a release, so for one
			// the question is just whether it already is the target.
			released := status.Method == buildinfo.MethodRelease
			same := selfupdate.Same(status.Target, status.Current)
			var skip bool
			switch {
			case released:
				skip = same || (want == "" && !status.UpdateAvailable)
			case !force:
				if !same {
					return refuseUpdate(status, want)
				}
				skip = true
			}
			if skip {
				if asJSON {
					return printJSON(out, res)
				}
				printStatus(out, status, want)
				return nil
			}

			view := newUpdateView(cmd.ErrOrStderr(), u.Exe)
			view.header(status.Current, status.Target)
			err = u.Install(ctx, status.Target, view.report)
			view.close()
			if err != nil {
				return fmt.Errorf("update to %s: %w", status.Target, err)
			}
			res.Updated, res.Path = true, u.Exe
			verb := "installed"
			if selfupdate.Newer(status.Current, status.Target) {
				verb = "downgraded to"
			}
			view.summary(verb, status.Target)
			if asJSON {
				return printJSON(out, res)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether an update is available")
	cmd.Flags().BoolVar(&force, "force", false, "replace a binary built from source or by go install")
	cmd.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	cmd.Flags().StringVar(&auto, "auto", "", "turn auto-update `on|off` instead of updating")
	for _, other := range []string{"check", "force", "json"} {
		cmd.MarkFlagsMutuallyExclusive("auto", other)
	}
	return cmd
}

// setAutoUpdate saves the auto_update setting as value says, "on" or "off", and
// points out anything that keeps it from having its effect.
func setAutoUpdate(cmd *cobra.Command, value string) error {
	if value != "on" && value != "off" {
		return fmt.Errorf("--auto takes on or off, not %q", value)
	}
	cfg, err := config.LoadSaved()
	if err != nil {
		return err
	}
	cfg.AutoUpdate = value == "on"
	if err := cfg.Save(); err != nil {
		return err
	}
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	fprintf(out, "auto-update is %s (saved in %s)\n", value, configFileForDisplay())
	if !cfg.Loaded {
		fprintf(errOut, "note: this created the config, so the TUI skips first-run setup; press c in it to edit\n")
	}
	if os.Getenv("VMONO_AUTO_UPDATE") != "" {
		fprintf(errOut, "note: VMONO_AUTO_UPDATE is set and overrides this\n")
	}
	if !cfg.AutoUpdate {
		return nil
	}
	if now, err := config.Load(); err == nil && !now.CheckForUpdates {
		fprintf(errOut, "note: check_for_updates is off, so nothing is installed until it is on\n")
	}
	if newUpdater().Method != buildinfo.MethodRelease {
		fprintf(errOut, "note: this vmono is not a release build, which auto-update leaves alone\n")
	}
	return nil
}

// describeStatus says in one line how the running build compares with the
// release, and what to run about it. want is the VERSION argument.
func describeStatus(w io.Writer, s selfupdate.Status, want string) string {
	target := accent(w, s.Target)
	command := "vmono update"
	if want != "" {
		command += " " + s.Target
	}
	switch {
	case selfupdate.Same(s.Target, s.Current):
		return fmt.Sprintf("vmono %s is up to date", target)
	case s.UpdateAvailable:
		next := "run `" + command + "`"
		if s.Method != buildinfo.MethodRelease {
			next = updateHint(s, want)
		}
		return fmt.Sprintf("vmono %s → %s available; %s", s.Current, target, next)
	case !selfupdate.Comparable(s.Current):
		return fmt.Sprintf("vmono %s cannot be compared with releases; the latest is %s", s.Current, target)
	case want == "":
		return fmt.Sprintf("vmono %s is newer than the latest release, %s", s.Current, target)
	default:
		return fmt.Sprintf("%s is older than the running vmono %s; run `%s` to downgrade", target, s.Current, command)
	}
}

// updateHint is how to update a build that did not come from a release.
func updateHint(s selfupdate.Status, want string) string {
	if s.Method == buildinfo.MethodGoInstall {
		version := "latest"
		if want != "" {
			version = s.Target
		}
		return "installed with go install; run `go install github.com/doneill612/vmono/cmd/vmono@" + version + "`, or pass --force"
	}
	return "built from source (" + s.Current + "); rebuild with `just install`, or pass --force"
}

// refuseUpdate is the error for replacing a build that did not come from a
// release without --force.
func refuseUpdate(s selfupdate.Status, want string) error {
	return fmt.Errorf("not replacing this vmono, which was %s to install the release build", updateHint(s, want))
}
