package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/harness"
	"github.com/doneill612/vmono/internal/manifest"
	"github.com/doneill612/vmono/internal/testutil"
)

// TestConversationPicker checks that the picker offers what the package's
// harness can do and every recorded conversation, which goes back to its own
// harness.
func TestConversationPicker(t *testing.T) {
	env := testutil.NewEnv(t)
	seed(t, env, "p", env.NewSource(t, "alpha"))
	d := newDriver(t, env, "")
	c := d.app.env.core
	c.Cfg.Harness["fake"] = config.Harness{Command: "sh", ContinueArgs: []string{"-c"}}
	c.Cfg.Harness["other"] = config.Harness{Command: "sh", ResumeArgs: []string{"-r", config.ConversationArg}}
	c.Cfg.DefaultHarness = "fake"
	p, err := c.Load("p")
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := c.LoadSessions(p)
	if err != nil || len(sessions) == 0 {
		t.Fatalf("sessions: %v, %v", sessions, err)
	}
	s := sessions[0]
	if err := c.RecordConversation(s, manifest.Conversation{Harness: "other", ID: "abc", Title: "Fix the bug"}); err != nil {
		t.Fatal(err)
	}

	m, err := newConversationPicker(d.app.env, "p", s.Name)
	if err != nil {
		t.Fatal(err)
	}
	view := m.View(100, 30)
	for _, want := range []string{"New conversation", "Continue the latest", "Fix the bug", "other"} {
		if !strings.Contains(view, want) {
			t.Errorf("picker lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "own list") {
		t.Errorf("offered a list the harness cannot show:\n%s", view)
	}

	choose := func(downs int) LaunchRequest {
		t.Helper()
		m.cursor = 0
		for range downs {
			m.Update(tea.KeyMsg{Type: tea.KeyDown})
		}
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if cmd == nil {
			t.Fatalf("choice %d launched nothing: %s", downs, m.msg)
		}
		return cmd().(launchMsg).req
	}
	if got := choose(1); got.Harness != "fake" || got.Start != (harness.Start{Mode: harness.ModeContinue}) {
		t.Errorf("continue = %+v", got)
	}
	if got := choose(9); got.Harness != "other" || got.Start != (harness.Start{Mode: harness.ModeResume, ID: "abc"}) || got.Session != s.Name {
		t.Errorf("resume = %+v", got)
	}
}
