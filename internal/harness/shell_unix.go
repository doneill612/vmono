//go:build !windows

package harness

import "os"

// defaultShell returns the user's shell, from $SHELL, or /bin/sh.
func defaultShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}
