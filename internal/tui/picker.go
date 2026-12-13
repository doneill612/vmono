package tui

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/doneill612/vmono/internal/core"
	"github.com/doneill612/vmono/internal/discover"
	"github.com/doneill612/vmono/internal/manifest"
	"github.com/doneill612/vmono/internal/paths"
	"github.com/doneill612/vmono/internal/terms"
)

// pickSel is one repo chosen in the picker, with the mode it was given.
type pickSel struct {
	Repo discover.Repo
	Mode string
	// Start is the base, or ref of a read-only one, chosen in the picker, ""
	// for the default. It is nil when nothing was chosen there.
	Start *string
}

// reposMsg delivers the known repos.
type reposMsg struct {
	repos []discover.Repo
	err   error
}

// pickerModel is the fuzzy-filterable table of every known repo. Space
// toggles membership, a and r set active or reference, b chooses what a repo
// starts from, Enter returns to the editor, and p adds a repo by path from
// anywhere on disk.
type pickerModel struct {
	e      *env
	items  []discover.Repo
	chosen map[string]string // repo path -> mode
	// had holds the members the editor already had, and starts the repos whose
	// base or ref was chosen here, in the mode they now have. Both are keyed by
	// repo path.
	had, starts map[string]manifest.Member
	// picking is the repo path the branch picker is open for.
	picking string
	loaded  bool
	spin    spinner.Model
	tb      *table
	filter  string

	done   func([]pickSel) screen
	cancel func() screen
}

// newPicker builds the picker. initial maps already-chosen repo paths to
// their members; extra are repos that must appear even if not discovered (a
// current member from outside any source root).
func newPicker(e *env, initial map[string]manifest.Member, extra []discover.Repo,
	done func([]pickSel) screen, cancel func() screen) *pickerModel {
	m := &pickerModel{e: e, chosen: map[string]string{}, had: initial, starts: map[string]manifest.Member{}, spin: newSpinner(), done: done, cancel: cancel,
		tb: newTable([]column{{title: " ", max: 3}, {title: "name", max: 28}, {title: "mode", max: 9}, {title: "base/ref", max: 24}, {title: "branch", max: 24, drop: 1}, {title: "path", flex: true}})}
	for k, v := range initial {
		m.chosen[k] = v.Mode
	}
	m.items = append(m.items, extra...)
	m.fill()
	return m
}

// Init implements screen. It starts the repo scan and the spinner that
// animates the placeholder until the scan reports back.
func (m *pickerModel) Init() tea.Cmd {
	c := m.e.core
	load := func() tea.Msg {
		repos, err := c.Repos()
		return reposMsg{repos: repos, err: err}
	}
	return tea.Batch(load, m.spin.Tick)
}

// Title implements screen.
func (m *pickerModel) Title() string {
	t := "Choose repos"
	if m.filter != "" {
		t += " /" + m.filter
	}
	return fmt.Sprintf("%s · %d selected", t, len(m.chosen))
}

// Crumb implements screen.
func (m *pickerModel) Crumb() string { return "repos" }

// Hints implements screen.
func (m *pickerModel) Hints() []hint {
	return []hint{
		{"space", "Toggle"}, {"a", "Active"}, {"r", "Read-only"}, {"b", "Base/ref"}, {"p", "Find by path"},
		{"/", "Filter"}, {"enter", "Done"}, {"esc", "Cancel"},
	}
}

// setFilter implements filterable.
func (m *pickerModel) setFilter(q string) {
	m.filter = q
	m.tb.setFilter(q)
	m.fill()
}

// filterValue implements filterable.
func (m *pickerModel) filterValue() string { return m.filter }

// fill rebuilds the table rows from the items and the current selection.
func (m *pickerModel) fill() {
	var rows []row
	for _, r := range m.items {
		mark, mode, start := styled("[ ]", styleDim), plain(""), ""
		if md, ok := m.chosen[r.Path]; ok {
			mark = styled("[x]", styleOK)
			mode = styled(terms.ModeLabel(md, false), styleOK)
			start = m.startShown(r.Path, md)
		}
		rows = append(rows, row{
			id:     r.Path,
			search: r.Name + " " + r.Path,
			cells:  []cell{mark, plain(r.Name), mode, plain(start), styled(r.Branch, styleDim), styled(paths.Contract(r.Path), styleDim)},
		})
	}
	switch {
	case !m.loaded:
		m.tb.empty = scanningLabel(m.spin, "scanning…")
	case len(m.items) == 0 && len(m.e.core.Cfg.SourceRoots) == 0:
		m.tb.empty = "No repos found, and no source root is configured. Press p to find a repo by path."
	case len(m.items) == 0:
		m.tb.empty = "No repos found. Press p to find one by path."
	default:
		m.tb.empty = "No match."
	}
	m.tb.setRows(rows)
}

// startShown returns what the chosen repo at path would start from in mode, ""
// for the default.
func (m *pickerModel) startShown(path, mode string) string {
	mem, ok := m.starts[path]
	if !ok {
		if mem, ok = m.had[path]; !ok {
			return ""
		}
		core.SetMode(&mem, mode)
	}
	return startFrom(mem)
}

// choose selects the repo at path in mode. A base or ref chosen here goes with
// it, unless it is not a branch and the repo is to be changed.
func (m *pickerModel) choose(path, mode string) tea.Cmd {
	m.chosen[path] = mode
	var note string
	if mem, ok := m.starts[path]; ok {
		note = core.SetMode(&mem, mode)
		m.starts[path] = mem
	}
	m.fill()
	if note != "" {
		return flash(note)
	}
	return nil
}

// member returns the repo at path as the member it would be in its mode, active
// when it is not chosen.
func (m *pickerModel) member(path string) manifest.Member {
	name := m.had[path].Name
	if name == "" {
		name = manifest.Slugify(filepath.Base(path))
	}
	mode := m.chosen[path]
	if mode == "" {
		mode = manifest.ModeActive
	}
	return manifest.Member{Name: name, Source: path, Mode: mode}
}

// picked records the base or ref chosen for the repo the branch picker was open
// for, which selects it.
func (m *pickerModel) picked(t branchPickedMsg) {
	mem := m.member(m.picking)
	setStartFrom(&mem, t.pick.name)
	m.chosen[m.picking], m.starts[m.picking] = mem.Mode, mem
	m.fill()
}

// addItem appends a repo unless it is already listed.
func (m *pickerModel) addItem(r discover.Repo) {
	for _, it := range m.items {
		if samePath(it.Path, r.Path) {
			return
		}
	}
	m.items = append(m.items, r)
	sort.SliceStable(m.items, func(i, j int) bool { return m.items[i].Name < m.items[j].Name })
}

// Update implements screen.
func (m *pickerModel) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch t := msg.(type) {
	case spinner.TickMsg:
		if m.loaded {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(t)
		m.tb.empty = scanningLabel(m.spin, "scanning…")
		return m, cmd
	case reposMsg:
		m.loaded = true
		if t.err != nil {
			return m, flashErr(t.err.Error())
		}
		for _, r := range t.repos {
			m.addItem(r)
		}
		m.fill()
		return m, nil
	case repoAddedMsg:
		if t.owner != screen(m) {
			return m, nil
		}
		m.addItem(t.repo)
		m.chosen[t.repo.Path] = manifest.ModeActive
		m.fill()
		m.tb.restore(t.repo.Path)
		return m, flash("added " + t.repo.Name)
	case branchPickedMsg:
		if t.owner == m {
			m.picked(t)
		}
		return m, nil
	case tea.KeyMsg:
		return m.updateKeys(t)
	}
	return m, nil
}

// updateKeys handles the main key map.
func (m *pickerModel) updateKeys(k tea.KeyMsg) (screen, tea.Cmd) {
	if m.tb.handleKey(k.String()) {
		return m, nil
	}
	cur, has := m.tb.selected()
	switch k.String() {
	case "esc":
		if m.filter != "" {
			m.setFilter("")
			return m, nil
		}
		return m, goTo(m, m.cancel())
	case "enter":
		return m, goTo(m, m.done(m.selection()))
	case "p":
		return m, push(m, newFinder(m.e, m))
	case " ", "space":
		if has {
			if _, on := m.chosen[cur.id]; on {
				delete(m.chosen, cur.id)
				delete(m.starts, cur.id)
				m.fill()
				return m, nil
			}
			return m, m.choose(cur.id, manifest.ModeActive)
		}
	case "a":
		if has {
			return m, m.choose(cur.id, manifest.ModeActive)
		}
	case "r":
		if has {
			return m, m.choose(cur.id, manifest.ModeReference)
		}
	case "b":
		if has {
			m.picking = cur.id
			return m, push(m, newStartPicker(m, m.e, m.member(cur.id)))
		}
	}
	return m, nil
}

// selection returns the chosen repos in list order.
func (m *pickerModel) selection() []pickSel {
	var out []pickSel
	for _, r := range m.items {
		if mode, ok := m.chosen[r.Path]; ok {
			sel := pickSel{Repo: r, Mode: mode}
			if mem, ok := m.starts[r.Path]; ok {
				start := startFrom(mem)
				sel.Start = &start
			}
			out = append(out, sel)
		}
	}
	return out
}

// View implements screen. While the repo scan is still running and the table
// already has rows (the current members of a package being edited), the
// table's empty-state placeholder never shows, so a spinner line is drawn
// beneath the rows to tell the user more repos are still being discovered.
func (m *pickerModel) View(w, h int) string {
	if m.loaded || len(m.tb.rows) == 0 || h < 3 {
		return m.tb.view(w, h)
	}
	return m.tb.view(w, h-2) + "\n\n " + styleDim.Render(scanningLabel(m.spin, "scanning for more repos…"))
}

// samePath compares two paths after resolving symlinks.
func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}
