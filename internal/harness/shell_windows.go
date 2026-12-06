//go:build windows

package harness

import (
	"os"
	"os/exec"
)

// defaultShell returns PowerShell 7 when it is installed, and otherwise the
// command interpreter %COMSPEC% names, or cmd.exe.
func defaultShell() string {
	if p, err := exec.LookPath("pwsh"); err == nil {
		return p
	}
	if s := os.Getenv("COMSPEC"); s != "" {
		return s
	}
	return "cmd.exe"
}
