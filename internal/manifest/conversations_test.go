package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// conversationDir returns an empty session directory.
func conversationDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestRecordConversation checks that a conversation is recorded once per
// harness and id, that later records fill in what was missing, and that the
// one seen last comes first.
func TestRecordConversation(t *testing.T) {
	dir := conversationDir(t)
	at := func(min int) time.Time { return time.Date(2026, 1, 1, 12, min, 0, 0, time.UTC) }
	for _, c := range []Conversation{
		{Harness: "claude", ID: "one", LastSeen: at(1), Source: SourceLaunch},
		{Harness: "claude", ID: "two", LastSeen: at(2), Source: "clear"},
		{Harness: "claude", ID: "one", LastSeen: at(3), Source: "startup", Title: "Fix\x1b[2J the\nbug", Transcript: "/t"},
		{Harness: "claude", ID: "one", LastSeen: at(4), Source: "compact"},
	} {
		if err := RecordConversation(dir, c); err != nil {
			t.Fatal(err)
		}
	}
	got := LoadConversations(dir)
	if len(got) != 2 || got[0].ID != "one" || got[1].ID != "two" {
		t.Fatalf("conversations = %+v", got)
	}
	one := got[0]
	if !one.Started.Equal(at(1)) || !one.LastSeen.Equal(at(4)) || one.Source != "startup" || one.Transcript != "/t" {
		t.Errorf("merged = %+v", one)
	}
	if one.Title != "Fix[2J the bug" {
		t.Errorf("title = %q", one.Title)
	}
	left, _ := filepath.Glob(filepath.Join(dir, Dir, "*"))
	if len(left) != 1 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

// TestRecordConversationRefuses checks that an id that could be read as a flag
// or holds odd characters is not recorded.
func TestRecordConversationRefuses(t *testing.T) {
	dir := conversationDir(t)
	for _, id := range []string{"", "-x", "--resume", "a b", "a;rm", "../x", strings.Repeat("a", 129)} {
		if err := RecordConversation(dir, Conversation{Harness: "claude", ID: id}); err == nil {
			t.Errorf("id %q was recorded", id)
		}
	}
	if err := RecordConversation(dir, Conversation{ID: "x"}); err == nil {
		t.Error("a conversation without a harness was recorded")
	}
	if err := RecordConversation(t.TempDir(), Conversation{Harness: "claude", ID: "x"}); err == nil {
		t.Error("recorded outside a session")
	}
}

func TestTouchConversation(t *testing.T) {
	dir := conversationDir(t)
	if err := TouchConversation(dir, "opencode", "ses_child", "child"); err != nil {
		t.Fatal(err)
	}
	if got := LoadConversations(dir); len(got) != 0 {
		t.Fatalf("touching an unknown conversation added it: %+v", got)
	}
	if err := RecordConversation(dir, Conversation{Harness: "opencode", ID: "ses_a", Title: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := TouchConversation(dir, "opencode", "ses_a", "new"); err != nil {
		t.Fatal(err)
	}
	if got := LoadConversations(dir); len(got) != 1 || got[0].Title != "new" {
		t.Errorf("conversations = %+v", got)
	}
}

func TestLoadConversationsIgnoresWhatItCannotRead(t *testing.T) {
	dir := conversationDir(t)
	if got := LoadConversations(dir); got != nil {
		t.Errorf("missing log = %+v", got)
	}
	if err := os.WriteFile(ConversationsPath(dir), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadConversations(dir); got != nil {
		t.Errorf("corrupt log = %+v", got)
	}
	if err := RecordConversation(dir, Conversation{Harness: "claude", ID: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := LoadConversations(dir); len(got) != 1 {
		t.Errorf("a corrupt log was not replaced: %+v", got)
	}
}
