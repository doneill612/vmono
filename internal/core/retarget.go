package core

import (
	"fmt"
	"path/filepath"

	"github.com/doneill612/vmono/internal/apply"
	"github.com/doneill612/vmono/internal/gitx"
	"github.com/doneill612/vmono/internal/manifest"
	"github.com/doneill612/vmono/internal/paths"
)

// defaultStart is the base, or ref, of a member that names none.
const defaultStart = "origin/HEAD"

// startOf returns what the member starts from: its base when it is active, else
// its ref.
func startOf(mem manifest.Member) string {
	if mem.Mode == manifest.ModeReference {
		return mem.Ref
	}
	return mem.Base
}

// SetBase changes what a member of the package starts from: the base of an
// active member, the ref of a reference one. An empty ref puts back the default,
// origin/HEAD. Only sessions started afterwards use it; see ApplyEdit.
func (c *Core) SetBase(p *Package, member, ref string) error {
	edited := clone(p.M)
	mem, ok := edited.Member(member)
	if !ok {
		return NotFound("package %s has no member %q", p.Name, member)
	}
	if ref == "" {
		ref = defaultStart
	}
	setStart(mem, ref)
	_, err := c.ApplyEdit(p, edited, EditOptions{})
	return err
}

// SetStarts fills in what the members of a package still to be created start
// from: all for every member that can start from it, which at least one must,
// and byMember for individual ones, in place of all. An active member takes it
// as its base and a reference member as its ref. Members without a name are
// given the one CreatePackage would.
func (c *Core) SetStarts(m *manifest.Manifest, all string, byMember map[string]string) error {
	names := map[string]bool{}
	for i := range m.Members {
		mem := &m.Members[i]
		if mem.Name == "" {
			src, err := paths.Abs(mem.Source)
			if err != nil {
				return err
			}
			mem.Name = manifest.Slugify(filepath.Base(src))
		}
		names[mem.Name] = true
	}
	for name := range byMember {
		if !names[name] {
			return fmt.Errorf("%q is not a member of %s", name, m.Name)
		}
	}
	var missed error
	found := false
	for i := range m.Members {
		mem := &m.Members[i]
		ref := byMember[mem.Name]
		if ref == "" && all != "" {
			try := *mem
			setStart(&try, all)
			if err := c.checkStart(try); err != nil {
				missed = err
				continue
			}
			ref, found = all, true
		}
		if ref != "" {
			setStart(mem, ref)
		}
	}
	if !found {
		return missed
	}
	return nil
}

// setStart sets what the member starts from, as startOf reads it.
func setStart(mem *manifest.Member, ref string) {
	if mem.Mode == manifest.ModeReference {
		mem.Ref = ref
	} else {
		mem.Base = ref
	}
}

// checkStart verifies what a member about to be saved starts from: that it
// resolves in the member's source and, for an active member, that it names a
// branch, since work has to merge into it. One that is not there is fetched for
// once when fetch_on_create is on. The default is not checked, so that a source
// with no commits yet can still be packaged.
func (c *Core) checkStart(mem manifest.Member) error {
	ref := startOf(mem)
	if ref == "" || ref == defaultStart {
		return nil
	}
	src, err := paths.Abs(mem.Source)
	if err != nil {
		return err
	}
	_, err = resolveRef(src, ref, nil)
	if err != nil && c.Cfg.FetchOnCreate {
		// A failed fetch leaves the error about the ref, which says more.
		_ = gitx.Fetch(src)
		_, err = resolveRef(src, ref, nil)
	}
	if err != nil {
		if remote := remoteCounterpart(src, ref); remote != "" {
			return fmt.Errorf("%s: there is no local branch %q; use %s", mem.Name, ref, shortRef(remote))
		}
		return fmt.Errorf("%s: %w", mem.Name, err)
	}
	if mem.Mode == manifest.ModeActive && !namesBranch(mem.Source, ref) {
		return fmt.Errorf("%s: %q is not a branch, so work cannot merge into it", mem.Name, ref)
	}
	return nil
}

// pinSteps returns the steps that keep the existing sessions on what they were
// started from when members' base or ref changes. A session with nothing of its
// own for the member records the old value, and one whose record is the new
// value drops it, so that it follows the package again. Worktrees are not
// touched.
func pinSteps(sessions []*Session, changes []manifest.Switch, srcs map[string]string) []apply.Step {
	var steps []apply.Step
	for _, s := range sessions {
		var mine []apply.Step
		for _, ch := range changes {
			name, src := ch.New.Name, srcs[ch.New.Name]
			was := s.S.Members[name]
			rec, verb, ref := pinned(s, was, ch, src)
			if rec == was {
				continue
			}
			mine = append(mine, apply.Step{
				Member: name,
				Name:   verb + " " + displayRef(src, ref),
				Run: func(func(string)) error {
					s.S.SetMember(name, rec)
					return manifest.SaveSession(s.Dir, s.S)
				},
				Undo: func() error {
					s.S.SetMember(name, was)
					return manifest.SaveSession(s.Dir, s.S)
				},
			})
		}
		if len(sessions) > 1 {
			labelSteps(mine, s.Name)
		}
		steps = append(steps, mine...)
	}
	return steps
}

// pinned returns what the session is to record about a member whose base or ref
// changes from was: rec, and how to word it, as verb and the ref it applies to.
func pinned(s *Session, was manifest.SessionMember, ch manifest.Switch, src string) (rec manifest.SessionMember, verb, ref string) {
	rec, old, now := was, startOf(ch.Old), startOf(ch.New)
	if ch.New.Mode == manifest.ModeReference {
		if rec.Ref == "" {
			rec.Ref, rec.BaseTip = pinName(src, old), checkedOut(s, ch.Old, src, old)
		}
		if rec.Ref == pinName(src, now) {
			rec.Ref, rec.BaseTip = "", ""
			return rec, "follow", now
		}
		return rec, "keep", old
	}
	if rec.Base == "" {
		rec.Base = old
		// The tip says where the branch's own commits begin if the old base
		// merges and is deleted. A branch built on another keeps that one's.
		if rec.From == "" {
			rec.BaseTip = tipOf(src, old)
		}
	}
	if rec.Base == now {
		rec.Base = ""
		if rec.From == "" {
			rec.BaseTip = ""
		}
		return rec, "follow", now
	}
	return rec, "keep", rec.Base
}

// pinName spells a package ref the way a session has to name it to mean the
// same: a plain local branch is otherwise taken for whichever of it and its
// remote copy is further ahead.
func pinName(src, ref string) string {
	if ref != "" && gitx.BranchExists(src, ref) {
		return localRefs + ref
	}
	return ref
}

// tipOf returns the commit ref stands for in src, "" when it cannot be told.
func tipOf(src, ref string) string {
	resolved, err := resolveRef(src, ref, nil)
	if err != nil {
		return ""
	}
	tip, err := gitx.ResolveRef(src, resolved)
	if err != nil {
		return ""
	}
	return tip
}

// checkedOut returns the commit a reference member's worktree in the session is
// at, else the one ref stands for.
func checkedOut(s *Session, mem manifest.Member, src, ref string) string {
	if head, err := gitx.ResolveRef(s.MemberDir(mem), "HEAD"); err == nil {
		return head
	}
	return tipOf(src, ref)
}
