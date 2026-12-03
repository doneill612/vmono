package cli

import (
	"os"
	"os/exec"
	"os/signal"
)

// restartProcess runs the binary at exe in place of this process, which Windows
// cannot replace: it starts it on the same console with the same arguments and
// environment, waits, and exits with its status. It returns only when the binary
// cannot be started.
func restartProcess(exe string) error {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	// Ctrl+C reaches both processes; only the new one should act on it.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	_ = cmd.Wait()
	os.Exit(cmd.ProcessState.ExitCode())
	return nil
}
