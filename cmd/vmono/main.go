// Command vmono manages packages: directories that bring several git
// repositories together as worktrees, with generated context for coding
// harnesses.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/doneill612/vmono/internal/cli"
	"github.com/doneill612/vmono/internal/harness"
	"github.com/doneill612/vmono/internal/selfupdate"
	"github.com/doneill612/vmono/internal/tui"
)

// main runs the root command. With no arguments the TUI opens; any
// subcommand is handled by Cobra. First, it removes what an earlier self-update
// could not.
func main() {
	selfupdate.CleanupOld()
	if err := cli.NewRoot(tui.Run).Execute(); err != nil {
		var he *harness.ExitError
		if !errors.As(err, &he) {
			fmt.Fprintln(os.Stderr, "vmono:", err)
		}
		os.Exit(cli.ExitCode(err))
	}
}
