package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/doneill612/vmono/internal/gitx"
	"github.com/doneill612/vmono/internal/manifest"
	"github.com/doneill612/vmono/internal/paths"
	"github.com/doneill612/vmono/internal/render"
)

// Finding kinds reported by Doctor.
const (
	KindBadManifest     = "bad-manifest"
	KindLegacyPackage   = "legacy-package"
	KindBadSession      = "bad-session"
	KindLandingSession  = "landing-session"
	KindOrphanSessDir   = "orphan-session-dir"
	KindOrphanDir       = "orphan-dir"
	KindMissingWorktree = "missing-worktree"
	KindMovedSource     = "moved-source"
	KindMissingSource   = "missing-source"
	KindForeignDir      = "foreign-dir"
	KindStaleWorktree   = "stale-worktree"
	KindOrphanWorktree  = "orphan-worktree"
	KindStaleInit       = "stale-init"
	KindIndexRebuilt    = "index"
	KindOpenCodePlugin  = "opencode-integration"
)

// openCodeV2 reports whether a harness command is OpenCode 2 or newer. It is a
// variable so tests can stand in for the binary.
var openCodeV2 = render.OpenCodeV2

// Finding is one piece of drift Doctor found.
type Finding struct {
	Kind    string `json:"kind"`
	Package string `json:"package,omitempty"`
	Session string `json:"session,omitempty"`
	Member  string `json:"member,omitempty"`
	Message string `json:"message"`
	// Fixed is true when --fix repaired it (or, for the index, when it was
	// rebuilt).
	Fixed bool `json:"fixed"`
}

// DoctorResult is the outcome of a Doctor run.
type DoctorResult struct {
	Packages int       `json:"packages"`
	Findings []Finding `json:"findings"`
}

// Informational reports whether a finding is only worth knowing, such as an
// optional integration that is not installed, rather than drift to repair.
func (f Finding) Informational() bool {
	return f.Kind == KindIndexRebuilt || f.Kind == KindOpenCodePlugin
}

// Remaining counts findings that are still unresolved. Informational ones
// never count.
func (r DoctorResult) Remaining() int {
	n := 0
	for _, f := range r.Findings {
		if !f.Fixed && !f.Informational() {
			n++
		}
	}
	return n
}

// Doctor looks for drift between manifests, worktrees and source repos:
// invalid manifests, packages from before sessions, directories with no
// manifest or session file, missing worktrees in any session, sources that
// moved, stale worktree entries and unclaimed worktrees. The
// worktree lists of every known source repo are checked, not only those of
// repos a surviving package uses, because a package directory deleted by
// hand takes its manifest with it and leaves its worktree entries behind in
// the source repos with nothing else pointing at them. It
// always rebuilds the index cache from the package root. With fix it
// repairs what is safe to repair: migrating a package from before sessions
// into a package with one session, converting sessions from when work landed on
// other branches, recreating missing worktrees, relocating a
// moved source by matching its remote, pruning stale entries, and removing an
// init workspace that a dead run left unchanged.
// Directories and worktrees it cannot attribute are only reported, never
// deleted. When OpenCodePlugin is set, it also notes a vmono OpenCode
// integration that is out of date, or one that is not installed though packages
// open with OpenCode 2.
func (c *Core) Doctor(fix bool) (DoctorResult, error) {
	res := DoctorResult{Findings: []Finding{}}
	root, err := c.PackageRoot()
	if err != nil {
		return res, err
	}
	add := func(f Finding) { res.Findings = append(res.Findings, f) }

	entries, err := os.ReadDir(root)
	if err != nil && !os.IsNotExist(err) {
		return res, err
	}
	var known []knownRepo
	if repos, rerr := c.Repos(); rerr == nil {
		for _, r := range repos {
			known = append(known, knownRepo{Path: r.Path, Remote: r.Remote})
		}
	}

	found := map[string]string{}
	var packages []*Package
	sources := map[string]bool{}
	claimed := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if _, err := os.Stat(manifest.Path(dir)); err != nil {
			add(Finding{Kind: KindOrphanDir, Package: e.Name(), Message: "directory has no manifest; not a package (left alone)"})
			continue
		}
		p, err := c.Load(e.Name())
		if errors.Is(err, manifest.ErrLegacy) {
			p = c.handleLegacy(e.Name(), fix, sources, claimed, add)
			if p == nil {
				continue
			}
		} else if err != nil {
			add(Finding{Kind: KindBadManifest, Package: e.Name(), Message: err.Error()})
			continue
		}
		if p.M.Name != e.Name() {
			add(Finding{Kind: KindBadManifest, Package: e.Name(), Message: fmt.Sprintf("manifest name %q does not match directory", p.M.Name)})
			continue
		}
		res.Packages++
		found[p.Name] = p.Dir
		packages = append(packages, p)
		c.checkPackage(p, known, fix, sources, claimed, add)
	}

	for _, r := range known {
		sources[realPath(r.Path)] = true
	}
	c.checkSources(root, sources, claimed, fix, add)
	c.checkOpenCodePlugin(packages, add)

	rebuilt := c.rebuildIndex(found)
	if rebuilt != "" {
		add(Finding{Kind: KindIndexRebuilt, Message: rebuilt, Fixed: true})
	}
	sort.SliceStable(res.Findings, func(i, j int) bool { return res.Findings[i].Package < res.Findings[j].Package })
	return res, nil
}

// checkOpenCodePlugin notes what the user may want to do about vmono's
// OpenCode integration. It is optional, and installing it is left to them, so
// --fix does not.
func (c *Core) checkOpenCodePlugin(packages []*Package, add func(Finding)) {
	if c.OpenCodePlugin == nil {
		return
	}
	installed, outdated := c.OpenCodePlugin()
	switch {
	case outdated:
		add(Finding{Kind: KindOpenCodePlugin,
			Message: "the installed OpenCode integration is from another version of vmono; `vmono integration install opencode` updates it"})
	case !installed:
		var names []string
		for _, p := range packages {
			_, h, err := c.Cfg.ResolveHarness("", p.M.Harness)
			if err == nil && h.Adapter == render.AdapterOpenCode && openCodeV2(h.Command) {
				names = append(names, p.Name)
			}
		}
		if len(names) > 0 {
			add(Finding{Kind: KindOpenCodePlugin,
				Message: fmt.Sprintf("optional: `vmono integration install opencode` adds vmono to OpenCode, which opens %s", strings.Join(names, ", "))})
		}
	}
}

// knownRepo is a source repo that could be a moved member's new home.
type knownRepo struct{ Path, Remote string }

// handleLegacy reports a package from before sessions and, with fix,
// migrates it, returning the freshly loaded package. Without fix, or when the
// migration fails, it returns nil after claiming the package's worktrees and
// sources so they are not reported as orphans.
func (c *Core) handleLegacy(name string, fix bool, sources, claimed map[string]bool, add func(Finding)) *Package {
	f := Finding{Kind: KindLegacyPackage, Package: name, Message: "package predates sessions; `vmono doctor --fix` migrates it to a package with one session"}
	if fix {
		if err := c.migratePackage(name); err != nil {
			f.Message = "could not migrate to sessions: " + err.Error()
			add(f)
			c.claimLegacy(name, sources, claimed)
			return nil
		}
		f.Message, f.Fixed = "migrated to a package with one session", true
		p, err := c.Load(name)
		if err != nil {
			add(f)
			add(Finding{Kind: KindBadManifest, Package: name, Message: err.Error()})
			return nil
		}
		add(f)
		return p
	}
	add(f)
	c.claimLegacy(name, sources, claimed)
	return nil
}

// claimLegacy marks a legacy package's sources and worktree directories as
// accounted for, from its schema 1 manifest.
func (c *Core) claimLegacy(name string, sources, claimed map[string]bool) {
	dir, err := c.PackageDir(name)
	if err != nil {
		return
	}
	m, _, err := manifest.LoadLegacy(dir)
	if err != nil {
		return
	}
	for _, mem := range m.Members {
		if src, err := paths.Abs(mem.Source); err == nil {
			sources[realPath(src)] = true
		}
		claimed[realPath(filepath.Join(dir, filepath.FromSlash(mem.Path)))] = true
	}
}

// checkPackage inspects one package: its members' sources once (they are
// package-level), then every session's worktrees. It collects the set of
// source repos in use into sources and the worktree directories that belong
// to a session into claimed.
func (c *Core) checkPackage(p *Package, known []knownRepo, fix bool, sources, claimed map[string]bool, add func(Finding)) {
	relocated := false
	usable := map[string]string{}
	for i := range p.M.Members {
		mem := &p.M.Members[i]
		src, err := paths.Abs(mem.Source)
		if err != nil {
			continue
		}
		if !isRepo(src) {
			newSrc, ok := findMovedSource(mem.Remote, known)
			switch {
			case !ok:
				add(Finding{Kind: KindMissingSource, Package: p.Name, Member: mem.Name,
					Message: fmt.Sprintf("source repo %s is gone and no known repo has remote %q", src, mem.Remote)})
				continue
			case !fix:
				add(Finding{Kind: KindMovedSource, Package: p.Name, Member: mem.Name,
					Message: fmt.Sprintf("source moved: %s -> %s", src, newSrc)})
				continue
			}
			mem.Source = paths.Contract(newSrc)
			src = newSrc
			relocated = true
			add(Finding{Kind: KindMovedSource, Package: p.Name, Member: mem.Name,
				Message: "source relocated to " + newSrc, Fixed: true})
		}
		sources[realPath(src)] = true
		usable[mem.Name] = src
	}

	c.checkSessionDirs(p, add)
	c.claimInit(p, fix, claimed, add)
	names, _ := p.Sessions()
	for _, name := range names {
		s, err := c.LoadSession(p, name)
		if err != nil {
			add(Finding{Kind: KindBadSession, Package: p.Name, Session: name, Message: err.Error()})
			continue
		}
		if s.S.Schema == manifest.LandingSessionSchema {
			f := Finding{Kind: KindLandingSession, Package: p.Name, Session: name,
				Message: "session predates pushing its own branches; `vmono doctor --fix` converts it, keeping its branch"}
			landed := s.S.Into
			if fix {
				if err := c.convertSession(s); err != nil {
					f.Message = "could not convert the session: " + err.Error()
				} else {
					f.Message, f.Fixed = "converted to push its own branches, which keep their names", true
				}
			}
			if left := unpushedLandings(s, landed, usable); len(left) > 0 {
				f.Message += "; what it landed on " + strings.Join(left, ", ") + " is not on a remote, and vmono no longer pushes it, so push it by hand"
			}
			add(f)
		}
		for _, mem := range p.M.Members {
			src, ok := usable[mem.Name]
			if !ok {
				continue
			}
			claimed[realPath(s.MemberDir(mem))] = true
			switch worktreeOf(src, s.MemberDir(mem)) {
			case wtForeign:
				add(Finding{Kind: KindForeignDir, Package: p.Name, Session: name, Member: mem.Name,
					Message: "directory exists but is not a worktree of " + src})
			case wtMissing:
				f := Finding{Kind: KindMissingWorktree, Package: p.Name, Session: name, Member: mem.Name,
					Message: "worktree directory is missing: " + mem.Path}
				if fix {
					if err := c.recreateMember(s, mem, src); err != nil {
						f.Message += " (could not recreate: " + err.Error() + ")"
					} else {
						f.Fixed = true
					}
				}
				add(f)
			}
		}
	}
	if relocated {
		if err := c.save(p, "doctor relocate sources"); err != nil {
			add(Finding{Kind: KindBadManifest, Package: p.Name, Message: "could not save relocated sources: " + err.Error()})
		}
	}
}

// checkSessionDirs reports directories inside a package that are not
// sessions: no session file, so vmono cannot tell what they are. They are
// left alone, since they may hold someone's work.
func (c *Core) checkSessionDirs(p *Package, add func(Finding)) {
	entries, err := os.ReadDir(p.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(manifest.SessionPath(filepath.Join(p.Dir, e.Name()))); err != nil {
			add(Finding{Kind: KindOrphanSessDir, Package: p.Name,
				Message: fmt.Sprintf("directory %s has no session file; not a session (left alone)", e.Name())})
		}
	}
}

// isRepo reports whether path is a non-bare git working tree.
func isRepo(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	_, bare, err := gitx.WorkTree(path)
	return err == nil && !bare
}

// findMovedSource returns the single known repo whose origin matches
// remote. An empty remote or an ambiguous match finds nothing.
func findMovedSource(remote string, known []knownRepo) (string, bool) {
	if remote == "" {
		return "", false
	}
	var match string
	for _, r := range known {
		if r.Remote == remote {
			if match != "" && match != r.Path {
				return "", false
			}
			match = r.Path
		}
	}
	return match, match != ""
}

// checkSources inspects each source repo's worktree list for entries under
// the package root. A stale entry (its directory is gone) is pruned with
// fix. A live entry no manifest claims is reported and left alone, since it
// may hold someone's work.
func (c *Core) checkSources(root string, sources, claimed map[string]bool, fix bool, add func(Finding)) {
	realRoot := realPath(root)
	var list []string
	for s := range sources {
		list = append(list, s)
	}
	sort.Strings(list)
	for _, src := range list {
		trees, err := gitx.WorktreeList(src)
		if err != nil {
			continue
		}
		var stale []Finding
		for _, wt := range trees {
			if !underDir(realPath(wt.Path), realRoot) && !underDir(filepath.Clean(wt.Path), filepath.Clean(root)) {
				continue
			}
			switch {
			case wt.Prunable:
				stale = append(stale, Finding{Kind: KindStaleWorktree,
					Message: fmt.Sprintf("%s has a stale worktree entry for %s", src, wt.Path)})
			case !claimed[realPath(wt.Path)]:
				add(Finding{Kind: KindOrphanWorktree,
					Message: fmt.Sprintf("%s has a worktree at %s that no package claims (left alone)", src, wt.Path)})
			}
		}
		pruned := len(stale) > 0 && fix && gitx.WorktreePrune(src) == nil
		for _, f := range stale {
			f.Fixed = pruned
			add(f)
		}
	}
}

// underDir reports whether p is inside dir.
func underDir(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}

// rebuildIndex replaces the cached package list with what is on disk,
// keeping last-opened times and launch history. It returns a description
// when it changed anything.
func (c *Core) rebuildIndex(found map[string]string) string {
	added, removed := 0, 0
	for name := range c.Idx.Packages {
		if _, ok := found[name]; !ok {
			c.Idx.RemovePackage(name)
			removed++
		}
	}
	for name, dir := range found {
		if cur, ok := c.Idx.Packages[name]; !ok || cur.Path != dir {
			c.Idx.SetPackage(name, dir)
			added++
		}
	}
	_ = c.Idx.Save()
	if added == 0 && removed == 0 {
		return ""
	}
	return fmt.Sprintf("index rebuilt: %d added or updated, %d removed", added, removed)
}
