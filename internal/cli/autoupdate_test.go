package cli

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/selfupdate"
	"github.com/doneill612/vmono/internal/selfupdate/selfupdatetest"
)

// opened is what running vmono with no arguments did.
type opened struct {
	notice, output string
	// failed is whether the notice reports a failure.
	failed bool
	// restarted is the binary vmono was started again from, "" when it was not.
	restarted string
}

// openTUI runs vmono with no arguments from a terminal, standing in for the TUI
// and for restarting.
func openTUI(t *testing.T) opened {
	t.Helper()
	savedInteractive, savedRestart := interactive, restart
	t.Cleanup(func() { interactive, restart = savedInteractive, savedRestart })
	interactive = func() bool { return true }
	var got opened
	restart = func(exe string) error { got.restarted = exe; return nil }
	ran := false
	root := NewRoot(func(notice string, failed bool) error {
		ran, got.notice, got.failed = true, notice, failed
		return nil
	})
	var out strings.Builder
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{}) // nil would take the test binary's own
	if err := root.Execute(); err != nil || !ran {
		t.Fatalf("vmono = %v, TUI opened %v", err, ran)
	}
	got.output = out.String()
	return got
}

// TestAutoUpdate checks that a release build with auto_update on installs a
// newer release and starts again before the TUI opens.
func TestAutoUpdate(t *testing.T) {
	exe := fakeUpdate(t, "0.3.0", "release")
	t.Setenv("VMONO_AUTO_UPDATE", "true")
	got := openTUI(t)
	if want := string(selfupdatetest.Binary("v0.4.0")); content(t, exe) != want {
		t.Errorf("binary = %q, want %q", content(t, exe), want)
	}
	if got.restarted != exe || !strings.Contains(got.output, "installed vmono v0.4.0") {
		t.Errorf("restarted %q, output %q", got.restarted, got.output)
	}
	if v := os.Getenv(updatedEnv); v != "v0.4.0" {
		t.Errorf("%s = %q for the new process", updatedEnv, v)
	}

	// The new process says so, and does not look again.
	next := openTUI(t)
	if next.notice != "updated to vmono v0.4.0" || next.failed || next.restarted != "" || next.output != "" {
		t.Errorf("after restarting: %+v", next)
	}
	if v := os.Getenv(updatedEnv); v != "" {
		t.Errorf("%s = %q is left for harnesses to inherit", updatedEnv, v)
	}
}

// TestAutoUpdateLeavesTheBinary covers what keeps an automatic update from
// happening. The TUI opens without a word in each case.
func TestAutoUpdateLeavesTheBinary(t *testing.T) {
	tests := []struct {
		name, current, method string
		env                   map[string]string
		interactive           bool
	}{
		{name: "off by default", current: "0.3.0", method: "release", interactive: true},
		{name: "checks off", current: "0.3.0", method: "release", interactive: true,
			env: map[string]string{"VMONO_AUTO_UPDATE": "true", "VMONO_CHECK_FOR_UPDATES": "false"}},
		{name: "not a terminal", current: "0.3.0", method: "release",
			env: map[string]string{"VMONO_AUTO_UPDATE": "true"}},
		{name: "source build", current: "0.3.0", method: "source", interactive: true,
			env: map[string]string{"VMONO_AUTO_UPDATE": "true"}},
		{name: "go install", current: "0.3.0", method: "go-install", interactive: true,
			env: map[string]string{"VMONO_AUTO_UPDATE": "true"}},
		{name: "up to date", current: "0.4.0", method: "release", interactive: true,
			env: map[string]string{"VMONO_AUTO_UPDATE": "true"}},
		{name: "offline", current: "0.3.0", method: "release", interactive: true,
			env: map[string]string{"VMONO_AUTO_UPDATE": "true", "VMONO_DOWNLOAD_BASE": "http://127.0.0.1:1/releases"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exe := fakeUpdate(t, tt.current, tt.method)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			saved := interactive
			t.Cleanup(func() { interactive = saved })
			interactive = func() bool { return tt.interactive }
			var out strings.Builder
			notice, _, err := autoUpdate(context.Background(), &out)
			if err != nil || notice != "" || out.Len() != 0 {
				t.Errorf("autoUpdate() = %q, %v, output %q", notice, err, out.String())
			}
			if got := content(t, exe); got != "old" {
				t.Errorf("binary replaced: %q", got)
			}
		})
	}
}

// TestAutoUpdateFailure checks that a release that cannot be installed is
// reported once, leaves the binary, and is not downloaded again right away.
func TestAutoUpdateFailure(t *testing.T) {
	exe := fakeUpdate(t, "0.3.0", "release")
	t.Setenv("VMONO_AUTO_UPDATE", "true")
	tries := 0
	fake := newUpdater
	newUpdater = func() *selfupdate.Updater {
		u := fake()
		u.Verify = func(context.Context, string) error { tries++; return errors.New("broken") }
		return u
	}
	first := openTUI(t)
	if !strings.Contains(first.notice, "auto-update to v0.4.0 failed") || !first.failed || first.restarted != "" {
		t.Errorf("first run: %+v", first)
	}
	second := openTUI(t)
	if second.notice != "" || second.output != "" || tries != 1 {
		t.Errorf("second run: %+v, %d tries", second, tries)
	}
	if got := content(t, exe); got != "old" {
		t.Errorf("binary replaced: %q", got)
	}
}

// TestUpdateAutoSetting checks that --auto saves the setting without updating,
// and keeps the environment's overrides out of the file.
func TestUpdateAutoSetting(t *testing.T) {
	exe := fakeUpdate(t, "0.3.0", "release")
	t.Setenv("VMONO_LAUNCHER", "tmux")
	saved := func() config.Config {
		t.Helper()
		cfg, err := config.LoadSaved()
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	for _, value := range []string{"on", "off"} {
		out, stderr, err := run(t, "update", "--auto", value)
		if err != nil || !strings.Contains(out, "auto-update is "+value) {
			t.Fatalf("update --auto %s = %q, %q, %v", value, out, stderr, err)
		}
		if cfg := saved(); cfg.AutoUpdate != (value == "on") || cfg.Launcher != config.LauncherDirect {
			t.Errorf("after --auto %s: auto_update %v, launcher %q", value, cfg.AutoUpdate, cfg.Launcher)
		}
	}
	for _, args := range [][]string{
		{"--auto", "maybe"},
		{"--auto", "on", "v0.4.0"},
		{"--auto", "on", "--check"},
		{"--auto", "on", "--force"},
	} {
		if _, _, err := run(t, append([]string{"update"}, args...)...); err == nil {
			t.Errorf("update %s succeeded", strings.Join(args, " "))
		}
	}
	if saved().AutoUpdate {
		t.Error("a refused command changed the setting")
	}
	if got := content(t, exe); got != "old" {
		t.Errorf("--auto replaced the binary: %q", got)
	}
}
