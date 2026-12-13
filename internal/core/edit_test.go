package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/gitx"
	"github.com/doneill612/vmono/internal/manifest"
	"github.com/doneill612/vmono/internal/testutil"
)

// newPackage creates a package with one active member "alpha" and one
// session named "work" on branch vmono/<name>. It returns the package, the
// session and alpha's source path.
func newPackage(t *testing.T, c *Core, env *testutil.Env, name string) (*Package, *Session, string) {
	t.Helper()
	a := env.NewSource(t, "alpha")
	p, s := newWork(t, c, request(name, []string{a}, nil))
	return p, s, a
}

// subjects returns a repo's commit subjects, newest first.
func subjects(t *testing.T, dir string) []string {
	t.Helper()
	return strings.Split(testutil.Git(t, dir, "log", "--format=%s"), "\n")
}

func TestDescribeRoleNoteRenderAndCommitAsAuthor(t *testing.T) {
	c, env := newCore(t)
	p, s, _ := newPackage(t, c, env, "ctx")
	c.Author = "agent:claude"

	purpose, context := "New purpose.", "Ticket PLAT-1."
	if err := c.Describe(p, DescribeOptions{Purpose: &purpose, Context: &context}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetRole(p, "alpha", "Owns\nthe thing"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddNote(p, "contracts v3 is frozen"); err != nil {
		t.Fatal(err)
	}

	agents, _ := os.ReadFile(filepath.Join(s.Dir, "AGENTS.md"))
	for _, want := range []string{"New purpose.", "Ticket PLAT-1.", "Owns the thing", "contracts v3 is frozen", "(agent:claude)"} {
		if !strings.Contains(string(agents), want) {
			t.Errorf("AGENTS.md missing %q", want)
		}
	}
	reloaded, err := c.Load("ctx")
	if err != nil || reloaded.M.Purpose != "New purpose." || reloaded.M.Notes[0].By != "agent:claude" {
		t.Fatalf("manifest not persisted: %+v, %v", reloaded, err)
	}

	log := subjects(t, p.Dir)
	want := []string{"vmono: note (agent:claude)", "vmono: role alpha (agent:claude)", "vmono: describe purpose+context (agent:claude)", "vmono: create ctx"}
	if strings.Join(log, "|") != strings.Join(want, "|") {
		t.Errorf("commit log = %v, want %v", log, want)
	}
	if out := testutil.Git(t, p.Dir, "status", "--porcelain"); out != "" {
		t.Errorf("package repo should be clean: %s", out)
	}

	if err := c.SetRole(p, "ghost", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown member = %v", err)
	}
	if err := c.AddNote(p, "  "); err == nil {
		t.Error("empty note must be rejected")
	}
	if err := c.Describe(p, DescribeOptions{}); err == nil {
		t.Error("describe with nothing to change must fail")
	}
}

func TestAutoCommitOff(t *testing.T) {
	c, env := newCore(t)
	p, _, _ := newPackage(t, c, env, "nocommit")
	c.Cfg.AutoCommit = false
	if err := c.AddNote(p, "hello"); err != nil {
		t.Fatal(err)
	}
	if got := subjects(t, p.Dir); len(got) != 1 {
		t.Errorf("auto_commit=false must not commit: %v", got)
	}
	if out := testutil.Git(t, p.Dir, "status", "--porcelain"); out == "" {
		t.Error("changes should be left uncommitted")
	}
}

func TestAddMemberAndRemoveMember(t *testing.T) {
	c, env := newCore(t)
	p, s, a := newPackage(t, c, env, "grow")
	b := env.NewSource(t, "beta")
	ref := env.NewSource(t, "contracts")

	added, err := c.AddMember(p, AddOptions{Source: b, Role: "second"})
	if err != nil || added.Name != "beta" || added.Path != "beta" {
		t.Fatalf("AddMember = %+v, %v", added, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "beta", "README.md")); err != nil {
		t.Error("worktree must exist immediately")
	}
	if _, err := c.AddMember(p, AddOptions{Source: ref, Reference: true, Role: "specs"}); err != nil {
		t.Fatal(err)
	}
	reloaded, _ := c.Load("grow")
	if len(reloaded.M.Members) != 3 || reloaded.M.Members[2].Path != "_ref/contracts" {
		t.Fatalf("manifest members = %+v", reloaded.M.Members)
	}
	if !strings.Contains(strings.Join(subjects(t, p.Dir), "|"), "vmono: add beta (user)") {
		t.Errorf("add not committed: %v", subjects(t, p.Dir))
	}
	ign, _ := os.ReadFile(filepath.Join(s.Dir, ".gitignore"))
	if !strings.Contains(string(ign), "/beta/") {
		t.Errorf(".gitignore not regenerated: %s", ign)
	}

	if _, err := c.AddMember(p, AddOptions{Source: a}); err == nil {
		t.Error("adding the same repo as a second active member must fail")
	}
	if _, err := c.AddMember(p, AddOptions{Source: b, Reference: true}); err == nil {
		t.Error("duplicate member name must fail")
	}

	// Remove: refused when dirty, allowed when forced, branch kept.
	testutil.WriteFile(t, filepath.Join(s.Dir, "beta", "wip.txt"), "x")
	_, err = c.RemoveMember(p, "beta", RemoveOptions{})
	if !errors.Is(err, ErrRefused) {
		t.Fatalf("dirty remove = %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "beta")); err != nil {
		t.Fatal("refused removal must leave the worktree")
	}
	res, err := c.RemoveMember(p, "beta", RemoveOptions{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.BranchesDeleted) != 1 || gitx.BranchExists(b, "vmono/grow/work") {
		t.Errorf("merged branch should be deleted: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "beta")); !os.IsNotExist(err) {
		t.Error("worktree should be gone")
	}
	if reloaded, _ = c.Load("grow"); len(reloaded.M.Members) != 2 {
		t.Errorf("member not dropped from manifest: %+v", reloaded.M.Members)
	}
	if _, err := c.RemoveMember(p, "ghost", RemoveOptions{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove unknown = %v", err)
	}
}

func TestAddMemberFailureLeavesManifestAlone(t *testing.T) {
	c, env := newCore(t)
	p, s, _ := newPackage(t, c, env, "safe")
	b := env.NewSource(t, "beta")

	_, err := c.AddMember(p, AddOptions{Source: b, Copy: []string{"../escape"}})
	if err == nil {
		t.Fatal("expected copy failure")
	}
	if len(p.M.Members) != 1 {
		t.Errorf("in-memory manifest changed: %+v", p.M.Members)
	}
	reloaded, _ := c.Load("safe")
	if len(reloaded.M.Members) != 1 {
		t.Errorf("on-disk manifest changed: %+v", reloaded.M.Members)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "beta")); !os.IsNotExist(err) {
		t.Error("failed add must be rolled back")
	}
	if gitx.BranchExists(b, "vmono/safe/work") {
		t.Error("created branch must be removed on rollback")
	}
	if list, _ := gitx.WorktreeList(b); len(list) != 1 {
		t.Errorf("stale worktree: %+v", list)
	}

	// Branch already exists in the new member's source.
	testutil.Git(t, b, "branch", "vmono/safe/work")
	var be *BranchExistsError
	if _, err := c.AddMember(p, AddOptions{Source: b}); !errors.As(err, &be) {
		t.Errorf("want BranchExistsError, got %v", err)
	}
	if _, err := c.AddMember(p, AddOptions{Source: b, ReuseBranch: true}); err != nil {
		t.Errorf("reuse should succeed: %v", err)
	}
}

func TestShow(t *testing.T) {
	c, env := newCore(t)
	p, s, _ := newPackage(t, c, env, "view")
	if err := c.AddNote(p, "first"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddNote(p, "second"); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, filepath.Join(s.Dir, "alpha", "README.md"), "changed")
	sh := c.Show(p, s)
	if sh.Name != "view" || sh.Session != "work" || sh.Purpose != "test purpose" || len(sh.Notes) != 2 || len(sh.Members) != 1 || len(sh.Sessions) != 1 {
		t.Fatalf("show = %+v", sh)
	}
	if sh.Notes[0].Text == sh.Notes[1].Text {
		t.Error("notes should be distinct")
	}
	m := sh.Members[0]
	if m.Dirty != 1 || m.Mode != manifest.ModeActive || m.Branch != "vmono/view/work" || m.Source == "" || m.Role == "" {
		t.Errorf("member = %+v", m)
	}
}

// edited returns a deep copy of the package manifest for editing.
func edited(p *Package) *manifest.Manifest { return clone(p.M) }

func TestApplyEditAddRemoveSwitchAndMeta(t *testing.T) {
	c, env := newCore(t)
	p, s, _ := newPackage(t, c, env, "diff")
	b := env.NewSource(t, "beta")

	// Metadata-only edit touches no worktrees.
	e := edited(p)
	e.Purpose = "edited purpose"
	e.Members[0].Role = "edited role"
	plan, err := c.ApplyEdit(p, e, EditOptions{})
	if err != nil || len(plan.Add) != 0 || len(plan.Remove) != 0 || len(plan.Update) != 1 || !plan.MetaChanged {
		t.Fatalf("meta edit: %+v, %v", plan, err)
	}
	if again, err := c.ApplyEdit(p, edited(p), EditOptions{}); err != nil || !again.Empty() {
		t.Errorf("no-op edit: %+v, %v", again, err)
	}

	// Add a member by editing the manifest text.
	e = edited(p)
	e.Members = append(e.Members, manifest.Member{Source: b, Mode: manifest.ModeActive, Role: "added"})
	if plan, err = c.ApplyEdit(p, e, EditOptions{}); err != nil || len(plan.Add) != 1 {
		t.Fatalf("add edit: %+v, %v", plan, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "beta", "README.md")); err != nil {
		t.Fatal("added member worktree missing")
	}

	// Switch beta active -> reference: branch kept; switching back needs reuse.
	e = edited(p)
	for i := range e.Members {
		if e.Members[i].Name == "beta" {
			e.Members[i].Mode, e.Members[i].Path, e.Members[i].Base, e.Members[i].Ref = manifest.ModeReference, "", "", ""
		}
	}
	if plan, err = c.ApplyEdit(p, e, EditOptions{}); err != nil || len(plan.Switch) != 1 {
		t.Fatalf("switch to reference: %+v, %v", plan, err)
	}
	if st, _ := gitx.StatusOf(filepath.Join(s.Dir, "_ref", "beta")); !st.Detached {
		t.Error("beta should now be a detached reference")
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "beta")); !os.IsNotExist(err) {
		t.Error("old active worktree should be gone")
	}
	if !gitx.BranchExists(b, "vmono/diff/work") {
		t.Error("switching modes must keep the branch")
	}
	e = edited(p)
	for i := range e.Members {
		if e.Members[i].Name == "beta" {
			e.Members[i].Mode, e.Members[i].Path, e.Members[i].Base, e.Members[i].Ref = manifest.ModeActive, "", "", ""
		}
	}
	var be *BranchExistsError
	if _, err = c.ApplyEdit(p, e, EditOptions{}); !errors.As(err, &be) {
		t.Fatalf("switch back without reuse = %v", err)
	}
	if _, err = c.ApplyEdit(p, e, EditOptions{ReuseBranch: true}); err != nil {
		t.Fatalf("switch back with reuse: %v", err)
	}

	// Removal of a dirty member is refused, then forced.
	testutil.WriteFile(t, filepath.Join(s.Dir, "beta", "wip"), "x")
	e = edited(p)
	e.Members = e.Members[:1]
	ep, err := c.PlanEdit(p, e)
	if err != nil || len(ep.Unsafe) != 1 || ep.Unsafe[0].Name != "beta" || ep.Unsafe[0].Session != "work" {
		t.Fatalf("PlanEdit unsafe = %+v, %v", ep, err)
	}
	if _, err := c.ApplyEdit(p, e, EditOptions{}); !errors.Is(err, ErrRefused) {
		t.Fatalf("dirty removal = %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "beta")); err != nil {
		t.Fatal("refused edit must change nothing")
	}
	if _, err := c.ApplyEdit(p, e, EditOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	reloaded, _ := c.Load("diff")
	if len(reloaded.M.Members) != 1 || reloaded.M.Purpose != "edited purpose" {
		t.Errorf("final manifest = %+v", reloaded.M)
	}
	if log := strings.Join(subjects(t, p.Dir), "|"); !strings.Contains(log, "vmono: edit (user)") {
		t.Errorf("edit not committed: %s", log)
	}
}

func TestApplyEditRejectsIdentityChangesAndReplacesSource(t *testing.T) {
	c, env := newCore(t)
	p, s, a := newPackage(t, c, env, "ident")

	e := edited(p)
	e.Name = "renamed"
	if _, err := c.ApplyEdit(p, e, EditOptions{}); err == nil {
		t.Error("renaming a package must be rejected")
	}
	e = edited(p)
	e.Members[0].Path = "../escape"
	if _, err := c.ApplyEdit(p, e, EditOptions{}); err == nil {
		t.Error("invalid manifest must be rejected")
	}

	// Pointing a member at a different base leaves its worktrees alone.
	testutil.Git(t, a, "branch", "release", "origin/main")
	e = edited(p)
	e.Members[0].Base = "release"
	plan, err := c.ApplyEdit(p, e, EditOptions{})
	if err != nil || len(plan.Retarget) != 1 || len(plan.Remove) != 0 || len(plan.Add) != 0 {
		t.Fatalf("retarget edit: %+v, %v", plan, err)
	}

	// Pointing it at a different repo re-creates it on the same path.
	e = edited(p)
	e.Members[0].Source, e.Members[0].Remote, e.Members[0].Base = env.NewSource(t, "beta"), "", ""
	plan, err = c.ApplyEdit(p, e, EditOptions{})
	if err != nil || len(plan.Remove) != 1 || len(plan.Add) != 1 {
		t.Fatalf("replace edit: %+v, %v", plan, err)
	}
	if br := gitx.CurrentBranch(filepath.Join(s.Dir, "alpha")); br != "vmono/ident/work" {
		t.Errorf("replaced worktree branch = %q", br)
	}
}

// TestEditingOutAMemberKeepsItsMergedBranch covers that an edit, which has no
// way to be told what to keep, does not delete merged branches.
func TestEditingOutAMemberKeepsItsMergedBranch(t *testing.T) {
	c, env := newCore(t)
	a, b := env.NewSource(t, "alpha"), env.NewSource(t, "beta")
	testutil.Git(t, b, "branch", "work")
	p := mustPackage(t, c, request("keep", []string{a, b}, nil))
	s, err := c.CreateSession(p, "work", SessionOptions{ReuseBranch: true})
	if err != nil {
		t.Fatal(err)
	}
	if m := fate(t, c, s, "beta"); m.Fate != BranchMerged {
		t.Fatalf("beta = %+v", m)
	}
	e := edited(p)
	e.Members = e.Members[:1]
	if _, err := c.ApplyEdit(p, e, EditOptions{}); err != nil {
		t.Fatal(err)
	}
	if !gitx.BranchExists(b, "work") {
		t.Error("the edit deleted a merged branch")
	}
}
