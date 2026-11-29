package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/selfupdate"
	"github.com/doneill612/vmono/internal/selfupdate/selfupdatetest"
	"github.com/doneill612/vmono/internal/testutil"
)

// fakeUpdate points `vmono update` at a releases page whose latest release is
// v0.4.0, and makes the running build look like version current installed by
// method. It returns the stand-in file the command would replace, so no test
// can overwrite the test binary.
func fakeUpdate(t *testing.T, current, method string) string {
	t.Helper()
	testutil.NewEnv(t)
	t.Setenv("VMONO_DOWNLOAD_BASE", selfupdatetest.NewServer(t, "v0.4.0", "v0.2.0"))
	exe := filepath.Join(t.TempDir(), "vmono")
	testutil.WriteFile(t, exe, "old")
	saved := newUpdater
	t.Cleanup(func() { newUpdater = saved })
	newUpdater = func() *selfupdate.Updater {
		u := saved()
		u.Current, u.Method, u.Exe = current, method, exe
		u.Verify = func(context.Context, string) error { return nil }
		return u
	}
	return exe
}

// content returns what the file at path holds.
func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestUpdateCheck(t *testing.T) {
	exe := fakeUpdate(t, "0.3.0", "release")
	out, _, err := run(t, "update", "--check", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var s selfupdate.Status
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("update --check --json = %q, %v", out, err)
	}
	want := selfupdate.Status{Current: "0.3.0", Target: "v0.4.0", UpdateAvailable: true, Method: "release"}
	if s != want {
		t.Errorf("status = %+v, want %+v", s, want)
	}
	if !strings.Contains(out, `"update_available": true`) {
		t.Errorf("JSON keys changed: %s", out)
	}
	for args, text := range map[string]string{
		"":       "vmono 0.3.0 → v0.4.0 available; run `vmono update`",
		"v0.2.0": "run `vmono update v0.2.0` to downgrade",
	} {
		out, _, err := run(t, append([]string{"update", "--check"}, strings.Fields(args)...)...)
		if err != nil || !strings.Contains(out, text) {
			t.Errorf("update --check %s = %q, %v; want %q", args, out, err, text)
		}
	}
	if got := content(t, exe); got != "old" {
		t.Errorf("--check replaced the binary: %q", got)
	}
	cache := content(t, filepath.Join(os.Getenv("VMONO_STATE_DIR"), "update-check.json"))
	if !strings.Contains(cache, `"latest":"v0.4.0"`) {
		t.Errorf("--check did not cache the latest release: %s", cache)
	}
}

func TestUpdateInstalls(t *testing.T) {
	tests := []struct {
		name, current string
		args          []string
		installed     string
		message       string
	}{
		{"latest", "0.3.0", nil, "v0.4.0", "installed vmono v0.4.0"},
		{"named older", "0.3.0", []string{"0.2.0"}, "v0.2.0", "downgraded to vmono v0.2.0"},
		{"already latest", "0.4.0", nil, "", "vmono v0.4.0 is up to date"},
		{"already named", "0.2.0", []string{"v0.2.0"}, "", "vmono v0.2.0 is up to date"},
		{"newer than latest", "0.5.0-rc.1", nil, "", "newer than the latest release"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exe := fakeUpdate(t, tt.current, "release")
			out, stderr, err := run(t, append([]string{"update"}, tt.args...)...)
			if err != nil {
				t.Fatalf("%v\n%s", err, stderr)
			}
			want := "old"
			if tt.installed != "" {
				want = string(selfupdatetest.Binary(tt.installed))
			}
			if got := content(t, exe); got != want {
				t.Errorf("binary = %q, want %q", got, want)
			}
			if all := out + stderr; !strings.Contains(all, tt.message) {
				t.Errorf("output = %q, want %q", all, tt.message)
			}
		})
	}
}

// TestUpdateNeedsForceOutsideReleases checks that a binary that did not come
// from a release is replaced only with --force.
func TestUpdateNeedsForceOutsideReleases(t *testing.T) {
	for method, hint := range map[string]string{
		"source":     "just install",
		"go-install": "go install github.com/doneill612/vmono/cmd/vmono@latest",
	} {
		t.Run(method, func(t *testing.T) {
			exe := fakeUpdate(t, "dev", method)
			_, _, err := run(t, "update")
			if err == nil || !strings.Contains(err.Error(), hint) || !strings.Contains(err.Error(), "--force") {
				t.Fatalf("update error = %v", err)
			}
			if ExitCode(err) != ExitError {
				t.Errorf("exit code = %d", ExitCode(err))
			}
			if got := content(t, exe); got != "old" {
				t.Fatalf("binary replaced without --force: %q", got)
			}

			out, stderr, err := run(t, "update", "--force", "--json")
			if err != nil {
				t.Fatalf("%v\n%s", err, stderr)
			}
			var res updateResult
			if err := json.Unmarshal([]byte(out), &res); err != nil || !res.Updated || res.Path != exe {
				t.Errorf("update --force --json = %q, %v", out, err)
			}
			if got := content(t, exe); got != string(selfupdatetest.Binary("v0.4.0")) {
				t.Errorf("binary = %q", got)
			}
		})
	}
}

// TestUpdateOfflineFails checks that an unreachable releases page is an
// ordinary error.
func TestUpdateOfflineFails(t *testing.T) {
	testutil.NewEnv(t)
	t.Setenv("VMONO_DOWNLOAD_BASE", "http://127.0.0.1:1/releases")
	_, _, err := run(t, "update", "--check")
	if err == nil || !strings.Contains(err.Error(), "check for updates") || ExitCode(err) != ExitError {
		t.Fatalf("update --check error = %v", err)
	}
}
