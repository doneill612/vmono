//go:build windows

package selfupdate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// oldSuffix marks a binary that an update moved aside.
const oldSuffix = ".old"

// replace moves the binary at next over exe. Windows will not overwrite or
// delete a running program but will rename it, so exe is first moved aside, and
// moved back if next cannot take its place. CleanupOld deletes it later.
func replace(next, exe string) error {
	old := exe + oldSuffix
	if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		// An earlier version is still running, so it keeps that name.
		old = fmt.Sprintf("%s.%d", old, time.Now().UnixNano())
	}
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(next, exe); err != nil {
		if undo := os.Rename(old, exe); undo != nil {
			return errors.Join(err, fmt.Errorf("vmono is now at %s; rename it back to %s: %w", old, exe, undo))
		}
		return err
	}
	// This succeeds only when nothing is running the old binary.
	_ = os.Remove(old)
	return nil
}

// CleanupOld deletes binaries that earlier updates of the running one moved
// aside. It does what it can: one that is still running stays for next time.
func CleanupOld() {
	if exe := executable(); exe != "" {
		removeOld(exe)
	}
}

// removeOld deletes the files replace moved exe aside to.
func removeOld(exe string) {
	dir := filepath.Dir(exe)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	prefix := filepath.Base(exe) + oldSuffix
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
