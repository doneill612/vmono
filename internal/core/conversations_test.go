package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/doneill612/vmono/internal/manifest"
)

// TestConversations checks that a conversation whose transcript is not there is
// left out, and that one is found by its id or an unambiguous start of it.
func TestConversations(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, manifest.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, "kept.jsonl")
	if err := os.WriteFile(kept, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c, s := &Core{}, &Session{Dir: dir}
	for _, conv := range []manifest.Conversation{
		{Harness: "claude", ID: "abc-1", Transcript: kept},
		{Harness: "claude", ID: "abc-2", Transcript: filepath.Join(dir, "gone.jsonl")},
		{Harness: "codex", ID: "def-1"},
	} {
		if err := c.RecordConversation(s, conv); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for _, conv := range c.Conversations(s) {
		ids = append(ids, conv.ID)
	}
	if len(ids) != 2 {
		t.Errorf("resumable = %v, want abc-1 and def-1", ids)
	}

	if got, err := c.FindConversation(s, "def"); err != nil || got == nil || got.ID != "def-1" {
		t.Errorf("by prefix: %+v, %v", got, err)
	}
	if got, err := c.FindConversation(s, "abc-1"); err != nil || got == nil || got.ID != "abc-1" {
		t.Errorf("by id: %+v, %v", got, err)
	}
	if _, err := c.FindConversation(s, "abc"); err == nil {
		t.Error("an ambiguous prefix found something")
	}
	if got, err := c.FindConversation(s, "zzz"); err != nil || got != nil {
		t.Errorf("unknown: %+v, %v", got, err)
	}
}
