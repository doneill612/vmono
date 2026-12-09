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

// ConversationSummary is how many conversations of a session can be resumed,
// and the one seen last.
type ConversationSummary struct {
	Count  int                    `json:"count"`
	Latest *manifest.Conversation `json:"latest,omitempty"`
}

// summarize condenses a session's conversations.
func (c *Core) summarize(s *Session) ConversationSummary {
	all := c.Conversations(s)
	out := ConversationSummary{Count: len(all)}
	if len(all) > 0 {
		out.Latest = &all[0]
	}
	return out
}

// ConversationList is the conversations of a session that can be resumed, the
// one seen last first.
type ConversationList struct {
	Package       string                  `json:"package"`
	Session       string                  `json:"session"`
	Conversations []manifest.Conversation `json:"conversations"`
	// Note says why the session's harness may have conversations that are not
	// listed.
	Note string `json:"note,omitempty"`
}

// ListConversations lists a session's conversations, noting when the harness
// the session opens with has some vmono does not hear of, or has to be told to
// trust vmono's hook first.
func (c *Core) ListConversations(s *Session) ConversationList {
	out := ConversationList{Package: s.Pkg.Name, Session: s.Name, Conversations: c.Conversations(s)}
	if out.Conversations == nil {
		out.Conversations = []manifest.Conversation{}
	}
	name, h, err := c.Cfg.ResolveHarness("", s.Pkg.M.Harness)
	if err != nil {
		return out
	}
	heard := slices.ContainsFunc(out.Conversations, func(conv manifest.Conversation) bool { return conv.Harness == name })
	switch {
	case h.Adapter == render.AdapterOpenCode && !c.Cfg.OpenCodeConversations && openCodeV2(h.Command):
		out.Note = "OpenCode conversations are recorded once opencode_conversations = true is set in config.toml"
	case !c.TracksConversations(h):
		out.Note = name + " conversations are not tracked"
	case !heard && h.Tool() == "codex":
		out.Note = "Codex reports conversations once you have trusted the project and approved vmono's hook with /hooks"
	case !heard && h.Tool() == "pi":
		out.Note = "Pi reports conversations once you have trusted the project"
	}
	return out
}

// ShortID returns the shortest start of id, of at least eight characters, that
// begins no other recorded conversation of the session, for lists that have no
// room for the whole of it.
func (c *Core) ShortID(s *Session, id string) string {
	n := min(len(id), 8)
	for _, other := range manifest.LoadConversations(s.Dir) {
		for other.ID != id && n < len(id) && strings.HasPrefix(other.ID, id[:n]) {
			n++
		}
	}
	return id[:n]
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
// it gives the harness their ids, or the session carries a hook for it. For
// OpenCode 2 that hook is written only when opencode_conversations is set.
func (c *Core) TracksConversations(h config.Harness) bool {
	switch {
	case len(h.NewArgs) > 0 || h.Adapter == render.AdapterClaudeCode:
		return true
	case h.Adapter == render.AdapterOpenCode:
		return c.Cfg.OpenCodeConversations && openCodeV2(h.Command)
	case h.Adapter == render.AdapterAgentSkills:
		return h.Tool() == "codex" || h.Tool() == "pi"
	}
	return false
}
