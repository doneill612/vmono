package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// ConversationsFile is the name of a session's conversation log, beside its
// session file. The session repo ignores it: it records what happened on this
// machine, and changes far too often to commit.
const ConversationsFile = "conversations.json"

// MaxConversations is how many conversations a log keeps, dropping the ones
// seen longest ago.
const MaxConversations = 200

// maxTitle is the most runes of a conversation's title that are kept.
const maxTitle = 120

// SourceLaunch is the source of a conversation vmono gave an id to when it
// started the harness, until the harness says how the conversation began.
const SourceLaunch = "launch"

// Conversation is one chat with a harness in a session, which the harness
// itself calls a session.
type Conversation struct {
	// Harness is the config key of the harness that holds the conversation, and
	// Adapter that harness's adapter.
	Harness string `json:"harness"`
	Adapter string `json:"adapter,omitempty"`
	// ID is what the harness calls the conversation, as it takes it back to
	// resume it.
	ID       string    `json:"id"`
	Started  time.Time `json:"started"`
	LastSeen time.Time `json:"last_seen"`
	// Source says how the conversation began, in the harness's words, such as
	// "startup" or "clear".
	Source string `json:"source,omitempty"`
	Title  string `json:"title,omitempty"`
	// Transcript is the file the harness said it keeps the conversation in. It
	// is only ever checked for existence, never read.
	Transcript string `json:"transcript,omitempty"`
}

// conversationLog is the layout of the conversations file.
type conversationLog struct {
	Conversations []Conversation `json:"conversations"`
}

// conversationID is what an id may look like. Ids arrive from harness hooks and
// are later passed to a harness as arguments, so one that could be read as a
// flag, or holds anything but plain characters, is not one.
var conversationID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ValidConversationID reports whether id can be recorded and resumed.
func ValidConversationID(id string) bool { return conversationID.MatchString(id) }

// ConversationsPath returns the conversation log inside a session directory.
func ConversationsPath(sessionDir string) string {
	return filepath.Join(sessionDir, Dir, ConversationsFile)
}

// LoadConversations returns a session's conversations, the one seen last first.
// The log is only a record of convenience, so a missing or unreadable one is
// empty and never an error.
func LoadConversations(sessionDir string) []Conversation {
	data, err := os.ReadFile(ConversationsPath(sessionDir))
	if err != nil {
		return nil
	}
	var log conversationLog
	if json.Unmarshal(data, &log) != nil {
		return nil
	}
	out := slices.DeleteFunc(log.Conversations, func(c Conversation) bool { return !ValidConversationID(c.ID) })
	sortConversations(out)
	return out
}

// RecordConversation adds c to a session's log, or brings the entry of the same
// harness and id up to date: it was seen again, and anything c knows that the
// entry did not is filled in. A zero LastSeen means now.
//
// The file is replaced atomically, so a reader never sees half of it. Two
// writers at the same moment can still lose one of the two updates, which the
// next hook of that conversation repairs.
func RecordConversation(sessionDir string, c Conversation) error {
	if !ValidConversationID(c.ID) {
		return fmt.Errorf("%q is not a conversation id", c.ID)
	}
	if c.Harness == "" {
		return errors.New("a conversation needs a harness")
	}
	if c.LastSeen.IsZero() {
		c.LastSeen = time.Now().UTC().Truncate(time.Second)
	}
	c.Title = cleanTitle(c.Title)
	all := LoadConversations(sessionDir)
	i := slices.IndexFunc(all, func(o Conversation) bool { return o.Harness == c.Harness && o.ID == c.ID })
	if i < 0 {
		if c.Started.IsZero() {
			c.Started = c.LastSeen
		}
		all = append(all, c)
	} else {
		have := &all[i]
		have.LastSeen = c.LastSeen
		if have.Source == "" || have.Source == SourceLaunch && c.Source != "" {
			have.Source = c.Source
		}
		for _, f := range []struct {
			have *string
			now  string
		}{{&have.Adapter, c.Adapter}, {&have.Title, c.Title}, {&have.Transcript, c.Transcript}} {
			if f.now != "" {
				*f.have = f.now
			}
		}
	}
	return saveConversations(sessionDir, all)
}

// TouchConversation marks a recorded conversation as seen now and retitles it
// when title is not empty. One that is not in the log is left out of it.
func TouchConversation(sessionDir, harness, id, title string) error {
	for _, c := range LoadConversations(sessionDir) {
		if c.Harness == harness && c.ID == id {
			return RecordConversation(sessionDir, Conversation{Harness: harness, ID: id, Title: title})
		}
	}
	return nil
}

// saveConversations writes the log, keeping the MaxConversations seen last.
func saveConversations(sessionDir string, all []Conversation) error {
	sortConversations(all)
	all = all[:min(len(all), MaxConversations)]
	data, err := json.MarshalIndent(conversationLog{Conversations: all}, "", "  ")
	if err != nil {
		return err
	}
	file := ConversationsPath(sessionDir)
	// The directory is not created: one without it is not a session.
	tmp, err := os.CreateTemp(filepath.Dir(file), ConversationsFile+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(append(data, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

// sortConversations orders conversations by when they were last seen, newest
// first, then by when they started.
func sortConversations(all []Conversation) {
	slices.SortStableFunc(all, func(a, b Conversation) int {
		if n := b.LastSeen.Compare(a.LastSeen); n != 0 {
			return n
		}
		return b.Started.Compare(a.Started)
	})
}

// cleanTitle makes a title safe to print: titles are often written by a model,
// so control and formatting characters, which could drive a terminal, are
// dropped, and long ones are cut.
func cleanTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	r := []rune(strings.TrimSpace(s))
	return string(r[:min(len(r), maxTitle)])
}
