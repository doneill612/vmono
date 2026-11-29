//go:build windows

package selfupdate

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRemoveOld checks that only what replace moved aside is deleted.
func TestRemoveOld(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "vmono.exe")
	for _, name := range []string{"vmono.exe", "vmono.exe.old", "vmono.exe.old.123", "other.exe.old"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	removeOld(exe)
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 {
		t.Errorf("left = %v, want vmono.exe and other.exe.old", left)
	}
}
