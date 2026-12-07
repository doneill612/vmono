package core

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/manifest"
	"github.com/doneill612/vmono/internal/render"
)

// Conversations returns the conversations of a session that can be resumed, the
// one seen last first. A conversation whose harness said where it keeps it, and
// where there is nothing, is left out: nothing was ever said in it, or the
// harness has since deleted it.
func (c *Core) Conversations(s *Session) []manifest.Conversation {
	return slices.DeleteFunc(manifest.LoadConversations(s.Dir), func(conv manifest.Conversation) bool {
		if conv.Transcript == "" {
			return false
		}
		_, err := os.Stat(conv.Transcript)
		return errors.Is(err, fs.ErrNotExist)
	})
}

// RecordConversation adds a conversation to a session's log or brings it up to
// date.
func (c *Core) RecordConversation(s *Session, conv manifest.Conversation) error {
	return manifest.RecordConversation(s.Dir, conv)
}

// TouchConversation marks a recorded conversation as seen, retitling it when
// title is not empty.
func (c *Core) TouchConversation(s *Session, harness, id, title string) error {
	return manifest.TouchConversation(s.Dir, harness, id, title)
}

// FindConversation returns the recorded conversation of a session whose id is
// ref, or the only one whose id begins with it. It returns nil when there is
// none, and an error when ref begins several.
func (c *Core) FindConversation(s *Session, ref string) (*manifest.Conversation, error) {
	var found []manifest.Conversation
	for _, conv := range manifest.LoadConversations(s.Dir) {
		if conv.ID == ref {
			return &conv, nil
		}
		if ref != "" && strings.HasPrefix(conv.ID, ref) {
			found = append(found, conv)
		}
	}
	switch len(found) {
	case 0:
		return nil, nil
	case 1:
		return &found[0], nil
	}
	ids := make([]string, len(found))
	for i, conv := range found {
		ids[i] = conv.ID
	}
	return nil, errors.New("more than one conversation begins with " + ref + ": " + strings.Join(ids, ", "))
}

// TracksConversations reports whether vmono hears of a harness's conversations:
// it gives the harness their ids, or the session carries a hook for it.
func (c *Core) TracksConversations(h config.Harness) bool {
	switch {
	case len(h.NewArgs) > 0 || h.Adapter == render.AdapterClaudeCode:
		return true
	case h.Adapter == render.AdapterOpenCode:
		return openCodeV2(h.Command)
	case h.Adapter == render.AdapterAgentSkills:
		return h.Tool() == "codex" || h.Tool() == "pi"
	}
	return false
}
