package core

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/doneill612/vmono/internal/apply"
	"github.com/doneill612/vmono/internal/gitx"
	"github.com/doneill612/vmono/internal/manifest"
)

// save is the single apply path every package change goes through, whether
// it comes from the TUI, the CLI or an agent: write the manifest, commit it
// to the package repo as "vmono: <op> (<author>)" when auto_commit is on, and
// regenerate the files of every session. The package repo's history records
// who changed what. Session repos hold only generated files, so the
// regenerated files are left for the next sync to commit rather than adding a
// commit to every session for every note.
func (c *Core) save(p *Package, op string) error {
	if err := manifest.Save(p.Dir, p.M); err != nil {
		return err
	}
	if err := c.RenderAll(p); err != nil {
		return err
	}
	if !c.Cfg.AutoCommit {
		return nil
	}
	_, err := gitx.CommitAll(p.Dir, fmt.Sprintf("vmono: %s (%s)", op, c.Author), "")
	return err
}

// clone deep-copies a manifest through its own encoding so callers can edit
// a copy and keep the original untouched if something fails.
func clone(m *manifest.Manifest) *manifest.Manifest {
	cp, err := manifest.Parse(manifest.Encode(m))
	if err != nil {
		// Encode output of a valid manifest always parses; fall back to a
		// shallow copy rather than panic.
		c := *m
		c.Members = append([]manifest.Member(nil), m.Members...)
		c.Notes = append([]manifest.Note(nil), m.Notes...)
		return &c
	}
	return cp
}

// DescribeOptions selects which free-text fields to replace. A nil field is
// left alone; a pointer to "" clears it.
type DescribeOptions struct {
	Purpose *string
	Context *string
	// Overview is the text package init recorded; clearing it makes the
	// package uninitialized again.
	Overview *string
}

// Describe replaces the purpose, context and/or overview.
func (c *Core) Describe(p *Package, opts DescribeOptions) error {
	if opts.Purpose == nil && opts.Context == nil && opts.Overview == nil {
		return errors.New("nothing to change: give a purpose, a context or an overview")
	}
	var what []string
	if opts.Purpose != nil {
		p.M.Purpose = *opts.Purpose
		what = append(what, "purpose")
	}
	if opts.Context != nil {
		p.M.Context = *opts.Context
		what = append(what, "context")
	}
	if opts.Overview != nil {
		switch text := strings.TrimSpace(*opts.Overview); {
		case text == "":
			p.M.Init = nil
		case p.M.Init == nil:
			p.M.Init = &manifest.Init{At: time.Now().Truncate(time.Second), By: c.Author, Members: memberNames(p.M), Overview: text}
		default:
			p.M.Init.Overview = text
		}
		what = append(what, "overview")
	}
	return c.save(p, "describe "+strings.Join(what, "+"))
}

// SetRole sets a member's one-line role.
func (c *Core) SetRole(p *Package, member, role string) error {
	mem, ok := p.M.Member(member)
	if !ok {
		return NotFound("package %s has no member %q", p.Name, member)
	}
	mem.Role = strings.Join(strings.Fields(role), " ")
	return c.save(p, "role "+member)
}

// AddNote appends a note stamped with the time and the current author.
func (c *Core) AddNote(p *Package, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("note text is empty")
	}
	p.M.Notes = append(p.M.Notes, manifest.Note{At: time.Now().Truncate(time.Second), By: c.Author, Text: text})
	return c.save(p, "note")
}

// AddOptions describes a member to add to an existing package.
type AddOptions struct {
	// Source is a path to the repo (resolve names with ResolveRepo first).
	Source string
	// Name overrides the default member name (the repo directory name).
	Name string
	// Reference adds a read-only reference member instead of an active one.
	Reference bool
	// Role is the member's one-line role.
	Role string
	// Ref is the ref for a reference member, or Base the base for an active
	// one. Both default to origin/HEAD.
	Ref, Base string
	// Copy lists untracked-file globs to copy into the new worktree.
	Copy []string
	// ReuseBranch checks out the package branch if it already exists.
	ReuseBranch bool
}

// AddMember adds a member to a package, and so to every session of it:
// validate, create its worktree in each session, copy files, then save the
// manifest and regenerate files. If any session's worktree steps fail they
// are undone in every session and the manifest is left unchanged, so the add
// lands everywhere or nowhere. A new worktree is usable immediately.
func (c *Core) AddMember(p *Package, opts AddOptions) (manifest.Member, error) {
	mem := manifest.Member{Source: opts.Source, Name: opts.Name, Role: strings.Join(strings.Fields(opts.Role), " "), Copy: opts.Copy}
	if opts.Reference {
		mem.Mode, mem.Ref = manifest.ModeReference, opts.Ref
	} else {
		mem.Mode, mem.Base = manifest.ModeActive, opts.Base
	}
	src, err := prepareMember(&mem)
	if err != nil {
		return mem, err
	}

	next := clone(p.M)
	next.Members = append(next.Members, mem)
	next.ApplyDefaults()
	if err := next.Validate(); err != nil {
		return mem, err
	}
	added := next.Members[len(next.Members)-1]
	if err := c.checkStart(added); err != nil {
		return added, err
	}

	srcs, err := memberSources(p.M)
	if err != nil {
		return added, err
	}
	srcs[added.Name] = src
	sessions, err := c.LoadSessions(p)
	if err != nil {
		return added, err
	}
	existing := make(map[string]map[string]bool, len(sessions))
	for _, s := range sessions {
		ex, err := preflightMembers(next, s.BranchFor, srcs, []manifest.Member{added}, always(opts.ReuseBranch), nil)
		if err != nil {
			return added, sessionErr(s, len(sessions), err)
		}
		existing[s.Name] = ex
	}

	var steps []apply.Step
	if len(sessions) > 0 {
		steps = c.fetchStep(src)
	}
	for _, s := range sessions {
		ss := c.addMemberSteps(s, added, src, branchPlan{exists: existing[s.Name][added.Name]})
		if len(sessions) > 1 {
			labelSteps(ss, s.Name)
		}
		steps = append(steps, ss...)
	}
	if err := (&apply.Runner{Events: c.Events, Rollback: true}).Run(steps); err != nil {
		return added, err
	}
	if err := recordCreated(sessions, []manifest.Member{added}, existing); err != nil {
		return added, err
	}
	p.M = next
	if err := c.save(p, "add "+added.Name); err != nil {
		return added, err
	}
	return added, nil
}

// always answers the same for every member.
func always(v bool) func(member string) bool { return func(string) bool { return v } }

// recordCreated records in each session that vmono made the branches of the
// active members added to it, other than those in existing, by session and
// member.
func recordCreated(sessions []*Session, added []manifest.Member, existing map[string]map[string]bool) error {
	for _, s := range sessions {
		changed := false
		for _, mem := range added {
			rec := s.S.Members[mem.Name]
			if mem.Mode != manifest.ModeActive || existing[s.Name][mem.Name] || rec.Created {
				continue
			}
			rec.Created, changed = true, true
			s.S.SetMember(mem.Name, rec)
		}
		if changed {
			if err := manifest.SaveSession(s.Dir, s.S); err != nil {
				return fmt.Errorf("session %s: %w", s.Name, err)
			}
		}
	}
	return nil
}

// forgetRef drops what each session checks a member out at, for one that is no
// longer a reference member.
func forgetRef(sessions []*Session, member string) error {
	for _, s := range sessions {
		rec := s.S.Members[member]
		if rec.Ref == "" {
			continue
		}
		rec.Ref, rec.BaseTip = "", ""
		s.S.SetMember(member, rec)
		if err := manifest.SaveSession(s.Dir, s.S); err != nil {
			return fmt.Errorf("session %s: %w", s.Name, err)
		}
	}
	return nil
}

// forgetBase drops the base each session keeps for a member, for one whose repo
// is another now.
func forgetBase(sessions []*Session, member string) error {
	for _, s := range sessions {
		rec := s.S.Members[member]
		if rec.Base == "" {
			continue
		}
		rec.Base = ""
		if rec.From == "" {
			rec.BaseTip = ""
		}
		s.S.SetMember(member, rec)
		if err := manifest.SaveSession(s.Dir, s.S); err != nil {
			return fmt.Errorf("session %s: %w", s.Name, err)
		}
	}
	return nil
}

// forgetMember drops what each session records about a member that has left
// the package.
func forgetMember(sessions []*Session, member string) error {
	for _, s := range sessions {
		if _, ok := s.S.Members[member]; !ok {
			continue
		}
		s.S.SetMember(member, manifest.SessionMember{})
		if err := manifest.SaveSession(s.Dir, s.S); err != nil {
			return fmt.Errorf("session %s: %w", s.Name, err)
		}
	}
	return nil
}

// sessionErr names the session in an error from a per-session check when the
// package has several, so the person knows which one to fix. With a single
// session the plain error reads better.
func sessionErr(s *Session, total int, err error) error {
	var be *BranchExistsError
	if total <= 1 || errors.As(err, &be) {
		return err
	}
	return fmt.Errorf("session %s: %w", s.Name, err)
}

// RemoveOptions tunes RemoveMember.
type RemoveOptions struct {
	// Force removes the member even if it has unsaved work.
	Force bool
	// KeepMerged keeps the member's branches whose work has been merged, which
	// are otherwise deleted.
	KeepMerged bool
}

// RemoveMember removes a member's worktree from every session and drops it
// from the manifest. It returns a *RefusedError, changing nothing, when the
// member has dirty files, untracked files or commits on no branch in any session
// and force was not given.
func (c *Core) RemoveMember(p *Package, name string, opts RemoveOptions) (DeleteResult, error) {
	var res DeleteResult
	mem, ok := p.M.Member(name)
	if !ok {
		return res, NotFound("package %s has no member %q", p.Name, name)
	}
	target := *mem
	sessions, err := c.LoadSessions(p)
	if err != nil {
		return res, err
	}
	if bad := unsafeOf(c.safetyAcross(sessions, []manifest.Member{target})); len(bad) > 0 && !opts.Force {
		return res, &RefusedError{Unsafe: bad}
	}
	for _, s := range sessions {
		if err := checkNotInside(s.MemberDir(target)); err != nil {
			return res, err
		}
	}
	var steps []apply.Step
	for _, s := range sessions {
		ss, err := c.removeMemberSteps(s, target, DeleteOptions{Force: opts.Force, KeepMerged: opts.KeepMerged}, &res)
		if err != nil {
			return res, err
		}
		if len(sessions) > 1 {
			labelSteps(ss, s.Name)
		}
		steps = append(steps, ss...)
	}
	if err := (&apply.Runner{Events: c.Events}).Run(steps); err != nil {
		return res, err
	}
	kept := p.M.Members[:0:0]
	for _, m := range p.M.Members {
		if m.Name != name {
			kept = append(kept, m)
		}
	}
	p.M.Members = kept
	if err := forgetMember(sessions, name); err != nil {
		return res, err
	}
	return res, c.save(p, "rm "+name)
}

// ShowMember is one member in Show: manifest fields plus, when Show is given
// a session, live status.
type ShowMember struct {
	MemberStatus
	Source   string   `json:"source"`
	Remote   string   `json:"remote,omitempty"`
	Base     string   `json:"base,omitempty"`
	Copy     []string `json:"copy,omitempty"`
	Hooks    bool     `json:"hooks,omitempty"`
	Setup    []string `json:"setup,omitempty"`
	Teardown []string `json:"teardown,omitempty"`
}

// ShowNote is a note as reported by Show.
type ShowNote struct {
	At   string `json:"at"`
	By   string `json:"by"`
	Text string `json:"text"`
}

// ShowSession is one session of the package as reported by Show.
type ShowSession struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
	SessionProgress
}

// ShowResult is everything an agent needs to know about its package and, when
// it is inside one, its session.
type ShowResult struct {
	Name string `json:"name"`
	// Path is the session directory when Session is set, otherwise the
	// package directory.
	Path string `json:"path"`
	// Session and Branch are set only when Show was given a session.
	Session string `json:"session,omitempty"`
	Branch  string `json:"branch,omitempty"`
	// SessionProgress is that of Session, and empty without one.
	SessionProgress
	Harness  string        `json:"harness,omitempty"`
	Purpose  string        `json:"purpose"`
	Context  string        `json:"context"`
	Init     *ShowInit     `json:"init,omitempty"`
	Notes    []ShowNote    `json:"notes"`
	Sessions []ShowSession `json:"sessions"`
	Members  []ShowMember  `json:"members"`
}

// ShowInit is what package init recorded, and how the members have changed
// since.
type ShowInit struct {
	At       string `json:"at"`
	By       string `json:"by"`
	Overview string `json:"overview"`
	// Added are members the overview does not cover, and Removed ones it
	// covers that the package no longer has.
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	// Suggestions are commands that await review.
	Suggestions []manifest.Suggestion `json:"suggestions"`
}

// Show reports the package's purpose, context, overview, notes (newest first), its
// sessions, and its members with mode and role. When s is not nil it is the
// caller's own session, and each member also carries live git status from
// that session's worktree and the result names the session and its branch.
func (c *Core) Show(p *Package, s *Session) ShowResult {
	out := ShowResult{
		Name: p.Name, Path: p.Dir, Harness: p.M.Harness,
		Purpose: strings.TrimSpace(p.M.Purpose), Context: strings.TrimSpace(p.M.Context),
		Notes: []ShowNote{}, Sessions: []ShowSession{}, Members: []ShowMember{},
	}
	if in := p.M.Init; in != nil {
		added, removed := p.M.InitDrift()
		out.Init = &ShowInit{At: in.At.Format(time.RFC3339), By: in.By, Overview: p.M.Overview(),
			Added: append([]string{}, added...), Removed: append([]string{}, removed...),
			Suggestions: append([]manifest.Suggestion{}, p.M.Pending()...)}
	}
	if s != nil {
		out.Path, out.Session, out.Branch = s.Dir, s.Name, s.S.Branch
	}
	for _, n := range p.M.RecentNotes(0) {
		out.Notes = append(out.Notes, ShowNote{At: n.At.Format(time.RFC3339), By: n.By, Text: n.Text})
	}
	if sessions, err := c.LoadSessions(p); err == nil {
		for _, sess := range sessions {
			out.Sessions = append(out.Sessions, ShowSession{Name: sess.Name, Path: sess.Dir, Branch: sess.S.Branch, SessionProgress: c.Status(sess).SessionProgress})
		}
	}
	for _, mem := range p.M.Members {
		base := mem.Base
		if s != nil {
			base = s.S.BaseFor(mem)
		}
		if mem.Mode == manifest.ModeReference {
			base = ""
		}
		sm := ShowMember{Source: mem.Source, Remote: mem.Remote, Base: base, Copy: mem.Copy, Hooks: mem.Hooks, Setup: mem.Setup, Teardown: mem.Teardown}
		if s != nil {
			sm.MemberStatus = memberStatus(s, mem)
		} else {
			sm.MemberStatus = MemberStatus{Name: mem.Name, Mode: mem.Mode, Path: mem.Path, Role: mem.Role}
		}
		out.Members = append(out.Members, sm)
	}
	if s != nil {
		statuses := make([]MemberStatus, len(out.Members))
		for i, m := range out.Members {
			statuses[i] = m.MemberStatus
		}
		out.SessionProgress = progressOf(statuses)
	}
	return out
}
