//go:build !windows

package selfupdate

import "os"

// replace moves the binary at next over exe. The rename is atomic, and a
// process still running the old binary keeps it.
func replace(next, exe string) error { return os.Rename(next, exe) }

// CleanupOld removes what replacing the running binary left behind, which is
// nothing on this system.
func CleanupOld() {}
