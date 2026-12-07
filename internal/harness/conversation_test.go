package harness

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/config"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// TestStartArgs pins the arguments each built-in harness is given to choose a
// conversation.
func TestStartArgs(t *testing.T) {
	built := config.DefaultHarnesses()
	for _, c := range []struct {
		harness string
		start   Start
		want    string // "" for none, "!" for refused
	}{
		{"claude", Start{Mode: ModeContinue}, "--continue"},
		{"claude", Start{Mode: ModeResume, ID: "abc"}, "--resume abc"},
		{"claude", Start{Mode: ModePick}, "--resume"},
		{"opencode", Start{}, ""},
		{"opencode", Start{Mode: ModeResume, ID: "ses_1"}, "--session ses_1"},
		{"opencode", Start{Mode: ModePick}, "!"},
		{"codex", Start{}, ""},
		{"codex", Start{Mode: ModeContinue}, "resume --last"},
		{"codex", Start{Mode: ModeResume, ID: "abc"}, "resume abc"},
		{"pi", Start{}, ""},
		{"pi", Start{Mode: ModeResume, ID: "abc"}, "--session abc"},
		{"pi", Start{Mode: ModeResume, ID: "--help"}, "!"},
		{"pi", Start{Mode: ModeResume}, "!"},
	} {
		got, newID, err := startArgs(c.harness, built[c.harness], c.start, nil)
		if c.want == "!" {
			if err == nil {
				t.Errorf("%s %+v: not refused: %q", c.harness, c.start, got)
			}
			continue
		}
		if err != nil || newID != "" || strings.Join(got, " ") != c.want {
			t.Errorf("%s %+v = %q, %q, %v; want %q", c.harness, c.start, got, newID, err, c.want)
		}
	}
}

// TestNewConversationID checks that Claude Code is given a fresh id for a new
// conversation, but not when other arguments could be choosing one.
func TestNewConversationID(t *testing.T) {
	claude := config.DefaultHarnesses()["claude"]
	args, id, err := startArgs("claude", claude, Start{}, nil)
	if err != nil || !uuidPattern.MatchString(id) || !slices.Equal(args, []string{"--session-id", id}) {
		t.Fatalf("new = %q, %q, %v", args, id, err)
	}
	if _, other, _ := startArgs("claude", claude, Start{}, nil); other == id {
		t.Error("the same id twice")
	}
	if args, id, _ := startArgs("claude", claude, Start{}, []string{"-c"}); len(args) != 0 || id != "" {
		t.Errorf("with pass-through args = %q, %q", args, id)
	}
	for _, own := range []string{"--continue", "-r", "--resume=abc"} {
		h := claude
		h.Args = []string{own}
		if args, _, _ := startArgs("claude", h, Start{}, nil); len(args) != 0 {
			t.Errorf("with %s configured = %q", own, args)
		}
	}
}

// TestPrepareResume checks the order of a launch's arguments and that a launch
// that only finds a harness running records no conversation.
func TestPrepareResume(t *testing.T) {
	c, s := fakeSetup(t, "")
	h := c.Cfg.Harness["fake"]
	h.Args, h.NewArgs, h.ResumeArgs = []string{"--own"}, []string{"--id", config.ConversationArg}, []string{"--resume", config.ConversationArg}
	c.Cfg.Harness["fake"] = h

	l, err := Prepare(c, s, "", Start{Mode: ModeResume, ID: "abc"}, []string{"more"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"--own", "--resume", "abc", "more"}; !slices.Equal(l.Args, want) {
		t.Errorf("args = %q, want %q", l.Args, want)
	}

	l, err = Prepare(c, s, "", Start{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.Opened(false)
	if got := c.Conversations(s); len(got) != 0 {
		t.Fatalf("recorded without starting: %+v", got)
	}
	l.Opened(true)
	if got := c.Conversations(s); len(got) != 1 || got[0].Harness != "fake" || got[0].ID != l.Args[2] {
		t.Errorf("conversations = %+v, args %q", got, l.Args)
	}
}
