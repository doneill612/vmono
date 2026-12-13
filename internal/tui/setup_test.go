package tui

import (
	"path/filepath"
	"testing"

	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/testutil"
)

func TestSettingsEditHooks(t *testing.T) {
	env := testutil.NewEnv(t)
	seed(t, env, "pay", env.NewSource(t, "alpha"))
	testutil.WriteFile(t, filepath.Join(env.Root, "cfg", "config.toml"),
		"[hooks]\npost_create = \"code .\"\n[hooks.pre_remove]\ncommand = \"exit 1\"\ntimeout = \"30s\"\n")
	d := newDriver(t, env, "")

	d.key("c")
	d.has("Hooks", "post_create", "code .", "exit 1")
	d.key("down", "down")
	for range "code ." {
		d.key("backspace")
	}
	d.key("down")
	d.key("ctrl+o")
	d.has("abort")
	d.key("enter")
	d.has("config saved")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.Hook{Command: "exit 1", Timeout: "30s", OnFailure: config.OnFailureAbort}
	if len(cfg.Hooks) != 1 || cfg.Hooks[config.HookPreRemove] != want {
		t.Errorf("hooks = %+v", cfg.Hooks)
	}
	if d.app.env.core.Cfg.Hooks[config.HookPreRemove].Command != "exit 1" {
		t.Error("saved hooks should apply without a restart")
	}
}

// TestSettingsAutoUpdate checks the auto-update switch: off to begin with,
// switched with space, saved with the rest, and warning when this build would
// be left alone.
func TestSettingsAutoUpdate(t *testing.T) {
	env := testutil.NewEnv(t)
	d := newDriver(t, env, "")
	d.key("c")
	d.has("Updates", "auto-update", "off")
	d.lacks("not a release build")
	d.key("up", "space") // the switch is last, so up from the first field
	d.has("not a release build")
	d.key("ctrl+o", "enter") // ctrl+o is for hooks, and does nothing here
	d.has("config saved")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AutoUpdate || !d.app.env.core.Cfg.AutoUpdate {
		t.Errorf("auto_update = %v saved, %v in use", cfg.AutoUpdate, d.app.env.core.Cfg.AutoUpdate)
	}

	d.key("c", "up", "space", "esc") // cancelling keeps what was saved
	if cfg, err = config.Load(); err != nil || !cfg.AutoUpdate {
		t.Errorf("after cancelling: auto_update = %v, %v", cfg.AutoUpdate, err)
	}
}

// TestSettingsHintsFollowFocus checks that the hint bar offers only the keys
// that act on the focused field: tab in the paths, ctrl+o in a hook and space
// on the auto-update switch.
func TestSettingsHintsFollowFocus(t *testing.T) {
	env := testutil.NewEnv(t)
	d := newDriver(t, env, "")
	d.key("c")
	d.has("Complete path", "Next field")
	d.lacks("Warn/abort on failure", "Switch auto-update")
	d.key("down", "down")
	d.has("Warn/abort on failure", "Save")
	d.lacks("Complete path", "Switch auto-update")
	d.key("up", "up", "up")
	d.has("Switch auto-update", "Save")
	d.lacks("Complete path", "Warn/abort on failure")
}
