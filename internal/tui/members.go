package tui

import (
	"fmt"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/doneill612/vmono/internal/core"
	"github.com/doneill612/vmono/internal/manifest"
	"github.com/doneill612/vmono/internal/paths"
	"github.com/doneill612/vmono/internal/terms"
)

// membersMsg delivers one session's members with live git status.
type membersMsg struct {
	id      string
	session *core.Session
	status  core.SessionStatus
	err     error
}

// memberActions lists everything the members view can do, in the order its
// menu shows it. Most act on the whole session; describe, copy path and push
// member act on the highlighted member. Each key is also the view's own shortcut.
var memberActions = []action{
	{id: "launch", label: "Launch", key: "o"},
	{id: "launch-with", label: "Launch with…", key: "l"},
	{id: "resume", label: "Resume…", key: "r"},
	{id: "describe", label: "Describe", key: "d"},
	{id: "copy", label: "Copy path", key: "y"},
	{id: "edit", label: "Edit package", key: "e"},
	{id: "sync", label: "Sync", key: "s"},
	{id: "fetch", label: "Fetch", key: "f"},
	{id: "push", label: "Push member", key: "p"},
	{id: "push-all", label: "Push all", key: "P"},
}

// membersModel is the drill-down from a session: one row per member with its
// branch or ref, how far that is published, and working tree state in that session.
type membersModel struct {
	e       *env
	name    string
	session string
	sess    *core.Session
	status  core.SessionStatus
	loaded  bool
	err     string
	tb      *table
	filter  string
	spin    spinner.Model
}

// newMembers builds the members view of one session of a package.
func newMembers(e *env, name, session string) *membersModel {
	m := &membersModel{e: e, name: name, session: session, spin: newSpinner(), tb: newTable([]column{
		{title: "name", max: 24},
		{title: "mode"},
		{title: "checked out", max: 32},
		{title: "changed", right: true},
		{title: "new", right: true},
		{title: "published", max: 36},
		{title: "head"},
		{title: "role", flex: true},
	})}
	m.fill()
	return m
}

// Init implements screen. It starts the load and the spinner that animates
// the placeholder until the status arrives.
func (m *membersModel) Init() tea.Cmd { return tea.Batch(m.load(), m.spin.Tick) }

// id identifies the session so stale results are ignored.
func (m *membersModel) id() string { return m.name + "/" + m.session }

// load reads the session and its member status off the UI goroutine.
func (m *membersModel) load() tea.Cmd {
	c, id := m.e.core, m.id()
	return func() tea.Msg {
		s, err := c.ResolveSession(id)
		if err != nil {
			return membersMsg{id: id, err: err}
		}
		return membersMsg{id: id, session: s, status: c.Status(s)}
	}
}

// Title implements screen.
func (m *membersModel) Title() string {
	n := len(m.tb.rows)
	if !m.loaded {
		n = -1
	}
	return frameTitle("members", m.id(), m.filter, n)
}

// Crumb implements screen.
func (m *membersModel) Crumb() string { return m.session }

// Hints implements screen.
func (m *membersModel) Hints() []hint {
	return []hint{
		{"enter", "Actions"}, {"o", "Open"}, {"l", "Launch…"}, {"d", "Describe"}, {"y", "Copy path"},
		{"e", "Edit package"}, {"s", "Sync"}, {"f", "Fetch"}, {"p", "Push member"}, {"P", "Push all"}, {"esc", "Back"},
	}
}

// setFilter implements filterable.
func (m *membersModel) setFilter(q string) {
	m.filter = q
	m.tb.setFilter(q)
}

// filterValue implements filterable.
func (m *membersModel) filterValue() string { return m.filter }

// previewSync implements previewer. The status the preview shows is already
// loaded, so there is nothing to start.
func (m *membersModel) previewSync() tea.Cmd { return nil }

// previewView implements previewer.
func (m *membersModel) previewView(w, h int) string {
	ms, ok := m.selectedMember()
	if !ok {
		return ""
	}
	return " " + styleLabel.Render(truncate(ms.Name, w-2)) + "\n" + buildMemberPreview(ms, w)
}

// footerHints implements footerHinter.
func (m *membersModel) footerHints() []hint {
	return []hint{{"enter", "actions"}, {"/", "filter"}, {"esc", "back"}}
}

// tbl implements tabular.
func (m *membersModel) tbl() *table { return m.tb }

// rowActions implements rowActor.
func (m *membersModel) rowActions() (rowContext, bool) {
	ms, ok := m.selectedMember()
	return rowContext{kind: "member", subject: ms.Name, label: ms.Name, items: memberActions}, ok
}

// selectedMember returns the highlighted member's status.
func (m *membersModel) selectedMember() (core.MemberStatus, bool) {
	r, ok := m.tb.selected()
	if !ok {
		return core.MemberStatus{}, false
	}
	for _, ms := range m.status.Members {
		if ms.Name == r.id {
			return ms, true
		}
	}
	return core.MemberStatus{}, false
}

// count formats a counter cell: dim zero, warning colour otherwise.
func count(n int, applicable bool) cell {
	if !applicable {
		return keyed("-", numKey(0), styleDim)
	}
	if n == 0 {
		return keyed("0", numKey(0), styleDim)
	}
	return keyed(fmt.Sprint(n), numKey(n), styleWarn)
}

// publishCell is how far a member's branch is from published and merged, in the
// warning colour when that wants attention.
func publishCell(ms core.MemberStatus) cell {
	switch ms.Publish {
	case core.PublishDiverged, core.PublishDeleted:
		return styled(ms.PublishText(), styleWarn)
	}
	return styled(ms.PublishText(), styleDim)
}

// memberRow builds one table row from a member's status.
func memberRow(ms core.MemberStatus) row {
	mode := plain(terms.ModeLabel(ms.Mode, false))
	if ms.Mode == manifest.ModeReference {
		mode.style = styleDim
	}
	where := plain(ms.Branch)
	if ms.Branch == "" {
		where = plain(ms.Ref)
	}
	switch {
	case ms.Missing:
		where = styled("missing", styleErr)
	case ms.Error != "":
		where = styled("error: "+ms.Error, styleErr)
	}
	head := ms.Head
	if len(head) > 8 {
		head = head[:8]
	}
	return row{
		id:     ms.Name,
		search: ms.Name + " " + ms.Branch + " " + ms.Role,
		cells: []cell{
			plain(ms.Name), mode, where,
			count(ms.Dirty, !ms.Missing), count(ms.Untracked, !ms.Missing),
			publishCell(ms), styled(head, styleDim),
			styled(ms.Role, styleDim),
		},
	}
}

// fill rebuilds the rows from the loaded status.
func (m *membersModel) fill() {
	var rows []row
	for _, ms := range m.status.Members {
		rows = append(rows, memberRow(ms))
	}
	switch {
	case m.err != "":
		m.tb.empty = m.err
	case !m.loaded:
		m.tb.empty = scanningLabel(m.spin, "loading…")
	case len(m.status.Members) == 0:
		m.tb.empty = "This package has no members."
	default:
		m.tb.empty = "No match."
	}
	m.tb.setRows(rows)
}

// Update implements screen.
func (m *membersModel) Update(msg tea.Msg) (screen, tea.Cmd) {
	switch t := msg.(type) {
	case spinner.TickMsg:
		if m.loaded {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(t)
		m.tb.empty = scanningLabel(m.spin, "loading…")
		return m, cmd
	case membersMsg:
		if t.id != m.id() {
			return m, nil
		}
		m.loaded = true
		if t.err != nil {
			m.err = t.err.Error()
			m.status = core.SessionStatus{}
			m.fill()
			return m, flashErr(m.err)
		}
		m.err, m.sess, m.status = "", t.session, t.status
		m.fill()
		return m, nil
	case refreshMsg:
		return m, m.load()
	case fetchedMsg:
		if t.name != m.name {
			return m, nil
		}
		if t.err != nil {
			return m, tea.Batch(flashErr("fetch "+t.name+": "+t.err.Error()), m.load())
		}
		return m, tea.Batch(flash(fmt.Sprintf("fetched %d member(s)", t.n)), m.load())
	case actionMsg:
		if t.owner != screen(m) {
			return m, nil
		}
		return m.act(t.id, t.subject)
	case tea.KeyMsg:
		return m.key(t)
	}
	return m, nil
}

// key handles the members key map.
func (m *membersModel) key(k tea.KeyMsg) (screen, tea.Cmd) {
	if m.tb.handleKey(k.String()) {
		return m, nil
	}
	switch k.String() {
	case "esc":
		if m.filter != "" {
			m.setFilter("")
			return m, nil
		}
		return m, pop(m)
	}
	if k.String() == "enter" {
		if ms, ok := m.selectedMember(); ok {
			return m, push(m, newActionMenu(m, "member", ms.Name, m.id(), memberActions))
		}
		return m, nil
	}
	if a, ok := findAction(memberActions, k.String()); ok {
		return m.act(a.id, m.selectedMemberName())
	}
	return m, nil
}

// memberByName returns the loaded status of the named member.
func (m *membersModel) memberByName(name string) (core.MemberStatus, bool) {
	for _, ms := range m.status.Members {
		if ms.Name == name {
			return ms, true
		}
	}
	return core.MemberStatus{}, false
}

// selectedMemberName returns the highlighted member's name, or "".
func (m *membersModel) selectedMemberName() string {
	ms, _ := m.selectedMember()
	return ms.Name
}

// act performs the members-view action with the given id. member is the row
// the action was chosen on; it is empty when nothing is highlighted, which
// only the member-specific actions mind.
func (m *membersModel) act(id, member string) (screen, tea.Cmd) {
	switch id {
	case "launch":
		return m, func() tea.Msg { return launchMsg{LaunchRequest{Package: m.name, Session: m.session}} }
	case "launch-with":
		return m, push(m, newLaunchPicker(m.e, m.name, m.session, "Launch with"))
	case "resume":
		p, err := newConversationPicker(m.e, m.name, m.session)
		if err != nil {
			return m, flashErr(err.Error())
		}
		return m, push(m, p)
	case "sync":
		return m, push(m, newProgress(m.e, syncSessionOp(m.e.core, m.name, m.session)))
	case "fetch":
		return m, tea.Batch(flash("fetching "+m.name+"…"), fetchAll(m.e.core, m.name))
	case "edit":
		if m.sess == nil {
			return m, nil
		}
		return m, push(m, newEditor(m.e, m.sess.Pkg))
	case "push-all":
		return m, startPush(m, m.e, m.name, m.session, nil)
	case "push":
		ms, ok := m.memberByName(member)
		switch {
		case !ok:
			return m, nil
		case ms.Mode == manifest.ModeReference:
			return m, flashErr(member + " is a reference member, which has no work of its own to push")
		}
		return m, startPush(m, m.e, m.name, m.session, []string{member})
	case "describe":
		if member != "" {
			return m, push(m, newDescribe(m.e, m.name, m.session, member))
		}
	case "copy":
		if member == "" || m.sess == nil {
			return m, nil
		}
		for _, mem := range m.sess.Pkg.M.Members {
			if mem.Name != member {
				continue
			}
			dir := m.sess.MemberDir(mem)
			if err := clipboard.WriteAll(dir); err != nil {
				return m, flashErr("could not copy: " + err.Error() + " — " + dir)
			}
			return m, flash("copied " + paths.Contract(dir))
		}
	}
	return m, nil
}

// View implements screen.
func (m *membersModel) View(w, h int) string { return m.tb.view(w, h) }
