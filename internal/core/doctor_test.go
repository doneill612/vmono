package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/gitx"
	"github.com/doneill612/vmono/internal/testutil"
)

// kinds returns the finding kinds in a result, in order.
func kinds(r DoctorResult) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Kind)
	}
	return out
}

func TestDoctorHealthyPackageHasNoFindings(t *testing.T) {
	c, env := newCore(t)
	_, _, _ = newPackage(t, c, env, "fine")
	res, err := c.Doctor(false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Packages != 1 || res.Remaining() != 0 {
		t.Errorf("healthy result = %+v", res)
	}
}

func TestDoctorFindsAndFixesMissingWorktreeAndStaleEntry(t *testing.T) {
	c, env := newCore(t)
	_, s, _ := newPackage(t, c, env, "drift")
	if err := os.RemoveAll(filepath.Join(s.Dir, "alpha")); err != nil {
		t.Fatal(err)
	}

	res, _ := c.Doctor(false)
	got := strings.Join(kinds(res), ",")
	if !strings.Contains(got, KindMissingWorktree) || !strings.Contains(got, KindStaleWorktree) || res.Remaining() != 2 {
		t.Fatalf("report-only findings = %v", res.Findings)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "alpha")); !os.IsNotExist(err) {
		t.Fatal("doctor without --fix must not change anything")
	}

	res, err := c.Doctor(true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Remaining() != 0 {
		t.Errorf("fix left findings: %+v", res.Findings)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "alpha", "README.md")); err != nil {
		t.Error("worktree not recreated")
	}
	if again, _ := c.Doctor(false); again.Remaining() != 0 {
		t.Errorf("not clean after fix: %+v", again.Findings)
	}
}

func TestDoctorRelocatesMovedSourceByRemote(t *testing.T) {
	c, env := newCore(t)
	_, s, a := newPackage(t, c, env, "moved")
	c.Cfg.SourceRoots = []string{filepath.Dir(a)}

	// Move the source repo elsewhere under the source root; it keeps its
	// remote. Detach the package's worktree registration first by removing
	// the worktree directory so the move is clean.
	if err := os.RemoveAll(filepath.Join(s.Dir, "alpha")); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(filepath.Dir(a), "alpha-renamed")
	if err := os.Rename(a, moved); err != nil {
		t.Fatal(err)
	}

	res, _ := c.Doctor(false)
	if !strings.Contains(strings.Join(kinds(res), ","), KindMovedSource) || res.Remaining() == 0 {
		t.Fatalf("report-only = %+v", res.Findings)
	}
	res, err := c.Doctor(true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Remaining() != 0 {
		t.Fatalf("fix left findings: %+v", res.Findings)
	}
	reloaded, _ := c.Load("moved")
	if !strings.HasSuffix(reloaded.M.Members[0].Source, "alpha-renamed") {
		t.Errorf("source not relocated: %q", reloaded.M.Members[0].Source)
	}
	if br := gitx.CurrentBranch(filepath.Join(s.Dir, "alpha")); br != "vmono/moved/work" {
		t.Errorf("worktree not rebuilt from the new source: %q", br)
	}
}

func TestDoctorReportsUnfixableAndRebuildsIndex(t *testing.T) {
	c, env := newCore(t)
	_, s, a := newPackage(t, c, env, "gone")
	root, _ := c.PackageRoot()

	if err := os.MkdirAll(filepath.Join(root, "random-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(s.Dir, "alpha")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(a); err != nil {
		t.Fatal(err)
	}
	// A package that exists on disk but the index never heard of, and an
	// index entry for one that vanished.
	c.Idx.RemovePackage("gone")
	c.Idx.SetPackage("ghost", filepath.Join(root, "ghost"))

	res, err := c.Doctor(true)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(kinds(res), ",")
	for _, want := range []string{KindOrphanDir, KindMissingSource, KindIndexRebuilt} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if res.Remaining() != 2 {
		t.Errorf("orphan dir and missing source should remain: %+v", res.Findings)
	}
	if _, ok := c.Idx.Packages["gone"]; !ok {
		t.Error("index should have been rebuilt to include the package on disk")
	}
	if _, ok := c.Idx.Packages["ghost"]; ok {
		t.Error("vanished package should be dropped from the index")
	}
	if _, err := os.Stat(filepath.Join(root, "random-dir")); err != nil {
		t.Error("doctor must never delete orphan directories")
	}
}

func TestDoctorBadManifest(t *testing.T) {
	c, env := newCore(t)
	_ = env
	root, _ := c.PackageRoot()
	bad := filepath.Join(root, "broken")
	testutil.WriteFile(t, filepath.Join(bad, ".vmono", "manifest.toml"), "not = [valid")
	res, err := c.Doctor(true)
	if err != nil || len(res.Findings) == 0 || res.Findings[0].Kind != KindBadManifest || res.Remaining() != 1 {
		t.Errorf("bad manifest result = %+v, %v", res, err)
	}
}

func TestInspect(t *testing.T) {
	c, env := newCore(t)
	a := env.NewSource(t, "alpha")
	ref := env.NewSource(t, "contracts")
	_, s := newWork(t, c, request("insp", []string{a}, []string{ref}))
	r, err := c.Inspect(s)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(r)
	if r.Package != "insp" || r.Session != "work" || len(r.Members) != 2 || r.Harness == nil || r.Harness.Name != "claude" {
		t.Fatalf("inspect = %s", data)
	}
	m := r.Members[0]
	want, _ := filepath.EvalSymlinks(filepath.Join(a, ".git"))
	got, _ := filepath.EvalSymlinks(m.GitCommonDir)
	if !m.Exists || got != want || m.Branch != "vmono/insp/work" || !filepath.IsAbs(m.Path) || m.RelPath != "alpha" {
		t.Errorf("active member = %+v", m)
	}
	if r.Members[1].Ref != "origin/HEAD" || r.Members[1].RelPath != "_ref/contracts" {
		t.Errorf("reference member = %+v", r.Members[1])
	}
	if r.LaunchEnv["VMONO_AUTHOR"] != "agent:claude" || r.LaunchEnv["VMONO_ROOT"] != s.Dir || r.LaunchEnv["VMONO_SESSION"] != "work" || r.LaunchEnv["VMONO_PACKAGE"] != "insp" {
		t.Errorf("launch env = %v", r.LaunchEnv)
	}
}

func TestDoctorPrunesStaleEntriesOfAHandDeletedPackage(t *testing.T) {
	c, env := newCore(t)
	p, _, a := newPackage(t, c, env, "gone")
	c.Cfg.SourceRoots = []string{filepath.Dir(a)}

	// Deleting the package directory by hand takes the manifest with it, so
	// no package refers to the source repo any more, but the repo still
	// lists the worktree.
	if err := os.RemoveAll(p.Dir); err != nil {
		t.Fatal(err)
	}

	res, err := c.Doctor(false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(kinds(res), ","); !strings.Contains(got, KindStaleWorktree) || res.Remaining() != 1 {
		t.Fatalf("report-only findings = %v", res.Findings)
	}
	if list, _ := gitx.WorktreeList(a); len(list) != 2 {
		t.Fatalf("doctor without --fix must not change anything: %+v", list)
	}

	res, err = c.Doctor(true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Remaining() != 0 {
		t.Errorf("fix left findings: %+v", res.Findings)
	}
	if list, _ := gitx.WorktreeList(a); len(list) != 1 {
		t.Errorf("stale entry should be pruned: %+v", list)
	}
	if again, _ := c.Doctor(false); again.Remaining() != 0 {
		t.Errorf("not clean after fix: %+v", again.Findings)
	}
}

// TestDoctorNotesTheOpenCodeIntegration pins when doctor mentions the OpenCode
// integration, and that doing so is never a problem to be repaired.
func TestDoctorNotesTheOpenCodeIntegration(t *testing.T) {
	c, env := newCore(t)
	_, _, _ = newPackage(t, c, env, "oc")
	was := openCodeV2
	t.Cleanup(func() { openCodeV2 = was })

	for _, tc := range []struct {
		name                string
		harness             string
		v2                  bool
		installed, outdated bool
		want                string
	}{
		{name: "missing", harness: "opencode", v2: true, want: "OpenCode, which opens oc"},
		{name: "current", harness: "opencode", v2: true, installed: true},
		{name: "outdated", harness: "opencode", v2: true, installed: true, outdated: true, want: "another version"},
		{name: "outdated, used or not", harness: "claude", installed: true, outdated: true, want: "another version"},
		{name: "OpenCode 1", harness: "opencode"},
		{name: "another harness", harness: "claude", v2: true},
	} {
		c.Cfg.DefaultHarness = tc.harness
		openCodeV2 = func(string) bool { return tc.v2 }
		c.OpenCodePlugin = func() (bool, bool) { return tc.installed, tc.outdated }
		res, err := c.Doctor(true)
		if err != nil {
			t.Fatal(err)
		}
		var notes []string
		for _, f := range res.Findings {
			if f.Kind == KindOpenCodePlugin {
				notes = append(notes, f.Message)
				if f.Fixed {
					t.Errorf("%s: --fix must not claim to install it", tc.name)
				}
			}
		}
		switch {
		case res.Remaining() != 0:
			t.Errorf("%s: a note is not a problem: %+v", tc.name, res.Findings)
		case tc.want == "" && len(notes) != 0:
			t.Errorf("%s: notes = %v, want none", tc.name, notes)
		case tc.want != "" && (len(notes) != 1 || !strings.Contains(notes[0], tc.want)):
			t.Errorf("%s: notes = %v, want one about %q", tc.name, notes, tc.want)
		}
	}

	c.OpenCodePlugin = nil
	if res, err := c.Doctor(false); err != nil || strings.Contains(strings.Join(kinds(res), ","), KindOpenCodePlugin) {
		t.Errorf("without a way to look: %+v, %v", res.Findings, err)
	}
}
