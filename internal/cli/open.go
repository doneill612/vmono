package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/doneill612/vmono/internal/harness"
	"github.com/doneill612/vmono/internal/launcher"
)

// launchHarness starts a prepared harness in the current terminal, for the
// direct launcher. It is a variable so tests can observe a launch without
// replacing the test process.
var launchHarness = harness.Run

// newOpenCmd builds `vmono open`, which launches a harness at a session
// root. Everything after `--` is passed through to the harness. With --shell
// it opens the user's shell there instead, and takes nothing for a harness.
// --continue, --resume and --pick choose the conversation the harness starts
// with, which is otherwise a new one.
//
// Where the harness or shell runs is up to the configured launcher (see package
// launcher): in this terminal, replacing vmono, by default; or in a tmux
// session or herdr workspace of the session's own, which `open` creates or goes
// to.
func newOpenCmd() *cobra.Command {
	var harnessName string
	var shell, latest, pick bool
	var resume string
	cmd := &cobra.Command{
		Use:   "open [pkg[/session]] [--harness H] [--continue|--resume ID|--pick|--shell] [-- ARGS]",
		Short: "Launch a harness, or a shell, at a session root",
		RunE: func(cmd *cobra.Command, args []string) error {
			pkgArgs, extra := args, []string(nil)
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				pkgArgs, extra = args[:dash], args[dash:]
			}
			if len(pkgArgs) > 1 {
				return errors.New("open takes at most one session; put harness arguments after --")
			}
			if shell && (harnessName != "" || len(extra) > 0) {
				return errors.New("--shell takes no harness or harness arguments")
			}
			c, err := loadCore()
			if err != nil {
				return err
			}
			s, err := c.ResolveSession(packageArg(pkgArgs))
			if err != nil {
				return err
			}
			var l *harness.Launch
			if shell {
				l, err = harness.PrepareShell(c, s)
			} else {
				name, start := harnessName, harness.Start{}
				switch {
				case cmd.Flags().Changed("resume"):
					if name, start, err = harness.Resume(c, s, harnessName, resume); err != nil {
						return err
					}
				case latest:
					start.Mode = harness.ModeContinue
				case pick:
					start.Mode = harness.ModePick
				}
				l, err = harness.Prepare(c, s, name, start, extra)
			}
			if err != nil {
				return err
			}
			_, err = launcher.Launch(c.Cfg, l, launcher.Opts{Replace: true, RunDirect: launchHarness})
			return err
		},
	}
	cmd.Flags().StringVar(&harnessName, "harness", "", "harness to launch (default: the package's, then the global default)")
	cmd.Flags().BoolVar(&shell, "shell", false, "open your shell there instead of a harness")
	cmd.Flags().BoolVar(&latest, "continue", false, "continue the harness's latest conversation")
	cmd.Flags().StringVar(&resume, "resume", "", "resume a conversation by its id, or the start of one")
	cmd.Flags().BoolVar(&pick, "pick", false, "choose a conversation in the harness's own list")
	cmd.MarkFlagsMutuallyExclusive("continue", "resume", "pick", "shell")
	return cmd
}
