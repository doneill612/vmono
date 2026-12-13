package core

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/testutil"
)

// branchAt makes branch in src and on its remote, one commit ahead of main.
func branchAt(t *testing.T, src, branch string) {
	t.Helper()
	pushFromElsewhere(t, src, branch, branch+".txt", branch+"\n")
	testutil.Git(t, src, "fetch", "--quiet", "origin")
}

func TestSessionsKeepTheirBaseWhenThePackagesChanges(t *testing.T) {
	c, env := newCore(t)
	a := env.NewSource(t, "alpha")
	branchAt(t, a, "next")
	m := request("pin", []string{a}, nil)
	m.Members[0].Base = "origin/next"
	p, old := newWork(t, c, m)
	if sha(t, filepath.Join(old.Dir, "alpha"), "HEAD") != sha(t, a, "origin/next") {
		t.Fatal("the first session must start from the package's base")
	}

	if err := c.SetBase(p, "alpha", ""); err != nil {
		t.Fatal(err)
	}
	old, err := c.LoadSession(p, "work")
	if err != nil {
		t.Fatal(err)
	}
	if rec := old.S.Members["alpha"]; rec.Base != "origin/next" || rec.BaseTip == "" {
		t.Errorf("kept record = %+v", rec)
	}
	fresh, err := c.CreateSession(p, "after", SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if sha(t, filepath.Join(fresh.Dir, "alpha"), "HEAD") != sha(t, a, "origin/main") {
		t.Error("a new session must start from the package's new base")
	}

	pushFromElsewhere(t, a, "next", "more.txt", "more\n")
	commitIn(t, filepath.Join(old.Dir, "alpha"), "work.txt")
	res, err := c.Update(old, UpdateOptions{})
	if err != nil || res.Members[0].Onto != "origin/next" || res.Members[0].Status != UpdateDone {
		t.Errorf("update = %+v, %v", res, err)
	}

	if err := c.SetBase(p, "alpha", "origin/next"); err != nil {
		t.Fatal(err)
	}
	old, _ = c.LoadSession(p, "work")
	if rec := old.S.Members["alpha"]; rec.Base != "" || rec.BaseTip != "" {
		t.Errorf("a session back on the package's base keeps nothing: %+v", rec)
	}
	fresh, _ = c.LoadSession(p, "after")
	if got := fresh.S.Members["alpha"].Base; got != "origin/HEAD" {
		t.Errorf("the second session keeps %q", got)
	}
}

func TestUpdateMovesOffAKeptBaseThatMerged(t *testing.T) {
	c, env := newCore(t)
	a := env.NewSource(t, "alpha")
	branchAt(t, a, "next")
	m := request("gone", []string{a}, nil)
	m.Members[0].Base = "origin/next"
	p, s := newWork(t, c, m)
	commitIn(t, filepath.Join(s.Dir, "alpha"), "work.txt")
	if err := c.SetBase(p, "alpha", ""); err != nil {
		t.Fatal(err)
	}

	testutil.Git(t, a, "push", "--quiet", "origin", "origin/next:main", ":next")
	s, _ = c.LoadSession(p, "work")
	res, err := c.Update(s, UpdateOptions{})
	if err != nil || res.Members[0].Onto != "origin/main" {
		t.Fatalf("update = %+v, %v", res, err)
	}
	s, _ = c.LoadSession(p, "work")
	if rec := s.S.Members["alpha"]; rec.Base != "" || rec.BaseTip != "" {
		t.Errorf("record after moving = %+v", rec)
	}
}

func TestSessionsKeepTheirRefWhenThePackagesChanges(t *testing.T) {
	c, env := newCore(t)
	a, b := env.NewSource(t, "alpha"), env.NewSource(t, "beta")
	testutil.Git(t, b, "tag", "v1")
	branchAt(t, b, "next")
	p, s := newWork(t, c, request("refpin", []string{a}, []string{b}))
	wt := filepath.Join(s.Dir, "_ref", "beta")
	was := sha(t, wt, "HEAD")

	if err := c.SetBase(p, "beta", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetBase(p, "beta", "origin/next"); err != nil {
		t.Fatal(err)
	}
	s, _ = c.LoadSession(p, "work")
	if got := s.S.Members["beta"].Ref; got != "origin/HEAD" {
		t.Errorf("kept ref = %q", got)
	}
	if _, err := c.Sync(s, SyncOptions{Refs: true}); err != nil {
		t.Fatal(err)
	}
	if sha(t, wt, "HEAD") != was {
		t.Error("the existing session's reference worktree must not move to the new ref")
	}
}

func TestBaseMustBeABranchThatExists(t *testing.T) {
	c, env := newCore(t)
	a := env.NewSource(t, "alpha")
	testutil.Git(t, a, "tag", "v1")
	for base, want := range map[string]string{"nope": "nope", "v1": "not a branch"} {
		m := request("bad", []string{a}, nil)
		m.Members[0].Base = base
		if _, err := c.CreatePackage(m); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("base %q: %v", base, err)
		}
	}

	p, _ := newWork(t, c, request("good", []string{a}, nil))
	if err := c.SetBase(p, "alpha", "nope"); err == nil {
		t.Error("an unknown base must be rejected")
	}
	if p.M.Members[0].Base != "origin/HEAD" {
		t.Errorf("a rejected base must change nothing: %q", p.M.Members[0].Base)
	}

	// A branch the source has not seen yet is fetched for.
	pushFromElsewhere(t, a, "late", "late.txt", "late\n")
	if err := c.SetBase(p, "alpha", "origin/late"); err != nil {
		t.Error(err)
	}
}
