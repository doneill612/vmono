package integrations

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// openCode returns the integration, a test Env and the directory it installs
// into under that Env.
func openCode(t *testing.T) (Integration, Env, string) {
	t.Helper()
	i, err := Get("opencode")
	if err != nil {
		t.Fatal(err)
	}
	e := testEnv(t)
	return i, e, filepath.Join(e.Home, ".config", "opencode", "plugins", "vmono")
}

// exists reports whether path is there.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// TestOpenCodeFilesAreEveryEmbeddedSource pins that each TypeScript source
// embedded for the plugin is installed, and nothing else is embedded.
func TestOpenCodeFilesAreEveryEmbeddedSource(t *testing.T) {
	i, _, _ := openCode(t)
	var embedded []string
	err := fs.WalkDir(files, "opencode", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			embedded = append(embedded, strings.TrimPrefix(p, "opencode/"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	listed := slices.Sorted(slices.Values(i.Files))
	if !slices.Equal(embedded, listed) {
		t.Errorf("embedded %v, installed %v", embedded, listed)
	}
}

func TestOpenCodeInstallAndUninstall(t *testing.T) {
	i, e, dir := openCode(t)
	if st := i.Status(e); st.Installed || st.Wired != "" {
		t.Errorf("status before install = %+v", st)
	}

	changes, err := i.Install(e)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != len(i.Files) {
		t.Errorf("changes = %+v", changes)
	}
	for _, f := range i.Files {
		source, err := files.ReadFile("opencode/" + f)
		if err != nil {
			t.Fatal(err)
		}
		got := read(t, filepath.Join(dir, f))
		header, body, _ := strings.Cut(got, "\n")
		if !strings.HasPrefix(header, openCodeMark+": vmono/"+f) || body != string(source) {
			t.Errorf("%s is not its header and source: %q", f, header)
		}
	}
	if st := i.Status(e); !st.Installed || st.Outdated || st.Wired != dir {
		t.Errorf("status = %+v", st)
	}
	if changes, err := i.Install(e); err != nil || len(changes) != 0 {
		t.Errorf("reinstall = %+v, %v", changes, err)
	}

	changes, err = i.Uninstall(e)
	if err != nil || len(changes) != len(i.Files) {
		t.Errorf("uninstall = %+v, %v", changes, err)
	}
	if exists(dir) || !exists(filepath.Dir(dir)) {
		t.Error("uninstall should remove vmono's directory and leave plugins/")
	}
	if changes, err := i.Uninstall(e); err != nil || len(changes) != 0 {
		t.Errorf("second uninstall = %+v, %v", changes, err)
	}
}

// TestOpenCodeChangesOnlyItsOwnFiles pins that an edited or leftover file of
// vmono's is replaced or removed, and a file without the mark is never
// removed.
func TestOpenCodeChangesOnlyItsOwnFiles(t *testing.T) {
	i, e, dir := openCode(t)
	if _, err := i.Install(e); err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(dir, "runner.ts")
	dropped := filepath.Join(dir, "old.ts")
	mine := filepath.Join(dir, "notes.md")
	write(t, edited, openCodeMark+"\nedited\n")
	if st := i.Status(e); !st.Outdated {
		t.Errorf("an edited file should be outdated: %+v", st)
	}
	if _, err := i.Install(e); err != nil {
		t.Fatal(err)
	}
	write(t, dropped, openCodeMark+": vmono/old.ts\n")
	write(t, mine, "mine\n")
	if st := i.Status(e); !st.Outdated {
		t.Errorf("a leftover file should be outdated: %+v", st)
	}

	changes, err := i.Install(e)
	if err != nil || len(changes) != 1 || changes[0] != (Change{Path: dropped, Action: "removed"}) {
		t.Errorf("reinstall = %+v, %v", changes, err)
	}
	if _, err := i.Uninstall(e); err != nil {
		t.Fatal(err)
	}
	if exists(edited) || read(t, mine) != "mine\n" {
		t.Error("uninstall should remove vmono's files and keep the user's")
	}
}

// TestOpenCodeCopiedByHand covers sources copied into place without the mark:
// they are not an install, and installing replaces them.
func TestOpenCodeCopiedByHand(t *testing.T) {
	i, e, dir := openCode(t)
	entry := filepath.Join(dir, openCodeEntry)
	write(t, entry, "export default {}\n")
	if st := i.Status(e); st.Installed {
		t.Errorf("status = %+v", st)
	}
	if changes, err := i.Uninstall(e); err != nil || len(changes) != 0 || !exists(entry) {
		t.Errorf("uninstall = %+v, %v", changes, err)
	}
	if _, err := i.Install(e); err != nil {
		t.Fatal(err)
	}
	if st := i.Status(e); !st.Installed || st.Outdated {
		t.Errorf("status = %+v", st)
	}
}

func TestOpenCodeConfigDirectory(t *testing.T) {
	_, e, _ := openCode(t)
	e.XDGConfigHome = filepath.Join(e.Home, "xdg")
	if got, want := openCodePluginDir(e), filepath.Join(e.XDGConfigHome, "opencode", "plugins", "vmono"); got != want {
		t.Errorf("with XDG_CONFIG_HOME: %s, want %s", got, want)
	}
	e.OpenCodeConfigDir = filepath.Join(e.Home, "oc")
	if got, want := openCodePluginDir(e), filepath.Join(e.OpenCodeConfigDir, "plugins", "vmono"); got != want {
		t.Errorf("with OPENCODE_CONFIG_DIR: %s, want %s", got, want)
	}
}

func TestOpenCodeRefusesVersion1UnlessForced(t *testing.T) {
	i, e, dir := openCode(t)
	e.OpenCodeIsV1 = func() bool { return true }
	if _, err := i.Install(e); err == nil || !strings.Contains(err.Error(), "--force") || exists(dir) {
		t.Errorf("install = %v", err)
	}
	e.Force = true
	if _, err := i.Install(e); err != nil || !exists(dir) {
		t.Errorf("forced install = %v", err)
	}
}

func TestOpenCodeRefusesASymlinkedDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating a symlink needs privileges on Windows")
	}
	i, e, dir := openCode(t)
	checkout := filepath.Join(e.Home, "checkout")
	source := filepath.Join(checkout, openCodeEntry)
	write(t, source, openCodeMark+"\nmine\n")
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(checkout, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := i.Install(e); err == nil {
		t.Error("install should refuse a symlink")
	}
	if _, err := i.Uninstall(e); err == nil {
		t.Error("uninstall should refuse a symlink")
	}
	if read(t, source) != openCodeMark+"\nmine\n" {
		t.Error("the link's target was changed")
	}
}
