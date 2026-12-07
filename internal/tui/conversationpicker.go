package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/doneill612/vmono/internal/harness"
	"github.com/doneill612/vmono/internal/manifest"
)

// conversationChoice is one line of the conversation picker: what to launch,
// and how it is shown.
type conversationChoice struct {
	label, detail string
	harness       string
	start         harness.Start
}

// conversationPicker lists the ways to start a session's harness: a new
// conversation, the harness's latest or its own list, and every conversation
// vmono has heard of, which can each be resumed.
type conversationPicker struct {
	pkg, session string
	e            *env
	choices      []conversationChoice
	cursor       int
	// note says why there may be conversations that are not listed.
	note, msg string
}

// newConversationPicker builds the picker for a session. The first choices are
// for the harness the package opens with, and leave out what it cannot do.
func newConversationPicker(e *env, pkg, session string) (*conversationPicker, error) {
	p, err := e.core.Load(pkg)
	if err != nil {
		return nil, err
	}
	s, err := e.core.LoadSession(p, session)
	if err != nil {
		return nil, err
	}
	name, h, err := harness.Resolve(e.core.Cfg, p.M, "")
	if err != nil {
		return nil, err
	}
	list := e.core.ListConversations(s)
	m := &conversationPicker{e: e, pkg: pkg, session: session, note: list.Note}
	for _, c := range []conversationChoice{
		{label: "New conversation", start: harness.Start{}},
		{label: "Continue the latest", start: harness.Start{Mode: harness.ModeContinue}},
		{label: "Pick in " + name + "'s own list", start: harness.Start{Mode: harness.ModePick}},
	} {
		if harness.Supports(h, c.start.Mode) {
			c.harness, c.detail = name, name
			m.choices = append(m.choices, c)
		}
	}
	for _, conv := range list.Conversations {
		m.choices = append(m.choices, conversationChoice{
			label:   conversationName(conv),
			detail:  conv.Harness + "  " + ago(conv.LastSeen),
			harness: conv.Harness,
			start:   harness.Start{Mode: harness.ModeResume, ID: conv.ID},
		})
	}
	return m, nil
}

// conversationName is what a conversation is called in a list: its title, or
// the start of its id when it has none.
func conversationName(c manifest.Conversation) string {
	if c.Title != "" {
		return c.Title
	}
	return "conversation " + c.ID[:min(len(c.ID), 8)]
}

// modal implements modalScreen.
func (p *conversationPicker) modal() {}

// Init implements screen.
func (p *conversationPicker) Init() tea.Cmd { return nil }

// Title implements screen.
func (p *conversationPicker) Title() string { return "resume" }

// Crumb implements screen. The dialog adds no breadcrumb.
func (p *conversationPicker) Crumb() string { return "" }

// Hints implements screen.
func (p *conversationPicker) Hints() []hint { return nil }

// Update implements screen.
func (p *conversationPicker) Update(msg tea.Msg) (screen, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return p, nil
	}
	switch k.String() {
	case "esc", "q", "n":
		return p, pop(p)
	case "up", "k":
		p.cursor = max(p.cursor-1, 0)
	case "down", "j":
		p.cursor = max(min(p.cursor+1, len(p.choices)-1), 0)
	case "enter":
		if len(p.choices) == 0 {
			return p, nil
		}
		c := p.choices[p.cursor]
		h, ok := p.e.core.Cfg.Harness[c.harness]
		switch {
		case !ok:
			p.msg = fmt.Sprintf("harness %q is no longer configured", c.harness)
		case !harness.Available(h):
			p.msg = fmt.Sprintf("%q is not on PATH", h.Command)
		case !harness.Supports(h, c.start.Mode):
			p.msg = fmt.Sprintf("%s cannot do that; set its arguments in config.toml", c.harness)
		default:
			return p, func() tea.Msg {
				return launchMsg{LaunchRequest{Package: p.pkg, Session: p.session, Harness: c.harness, Start: c.start}}
			}
		}
	}
	return p, nil
}

// View implements screen. A long list scrolls to keep the cursor in sight.
func (p *conversationPicker) View(w, h int) string {
	var b strings.Builder
	b.WriteString(" " + styleTitle.Render("Resume") + styleDim.Render("  "+p.pkg+"/"+p.session) + "\n\n")
	rows := max(h-10, 3)
	first := max(min(p.cursor-rows/2, len(p.choices)-rows), 0)
	labelW := min(max(w-40, 20), 56)
	for i := first; i < min(first+rows, len(p.choices)); i++ {
		c := p.choices[i]
		cursor := "  "
		if i == p.cursor {
			cursor = styleSelected.Render("▸ ")
		}
		b.WriteString(" " + cursor + fit(c.label, labelW, false) + "  " + styleDim.Render(c.detail) + "\n")
	}
	if p.note != "" {
		b.WriteString("\n " + styleDim.Render(truncate(p.note, max(w-10, 20))) + "\n")
	}
	if p.msg != "" {
		b.WriteString("\n " + styleWarn.Render(p.msg) + "\n")
	}
	b.WriteString("\n " + keyHelp("enter", "launch", "↑/↓", "choose", "esc", "not now"))
	return dialog("resume", b.String(), w-4)
}
