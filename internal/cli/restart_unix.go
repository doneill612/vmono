//go:build !windows

package cli

import (
	"os"
	"syscall"
)

// restartProcess replaces this process with the binary at exe, keeping the
// arguments and environment. It returns only when that fails.
func restartProcess(exe string) error {
	return syscall.Exec(exe, os.Args, os.Environ())
}
