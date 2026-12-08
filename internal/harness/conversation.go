package harness

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strings"

	"github.com/doneill612/vmono/internal/config"
	"github.com/doneill612/vmono/internal/core"
)

// Mode says how a harness is asked to choose its conversation.
type Mode int

const (
	// ModeNew starts a new conversation, which is what every harness does when
	// told nothing.
	ModeNew Mode = iota
	// ModeContinue carries on the latest conversation at the session root.
	ModeContinue
	// ModeResume carries on the conversation with a given id.
	ModeResume
	// ModePick lets the user choose in the harness's own list.
	ModePick
)

// Start is the conversation a harness is asked to start with. The zero value
// is a new one.
type Start struct {
	Mode Mode
	// ID is the conversation to resume, for ModeResume alone.
	ID string
}

// Flags returns the `vmono open` flags that ask for the same start.
func (s Start) Flags() []string {
	switch s.Mode {
	case ModeContinue:
		return []string{"--continue"}
	case ModeResume:
		return []string{"--resume", s.ID}
	case ModePick:
		return []string{"--pick"}
	}
	return nil
}

// Supports reports whether a harness can be asked to start in a mode.
func Supports(h config.Harness, m Mode) bool {
	switch m {
	case ModeContinue:
		return len(h.ContinueArgs) > 0
	case ModeResume:
		return len(h.ResumeArgs) > 0
	case ModePick:
		return len(h.PickArgs) > 0
	}
	return true
}

// Resume returns the start that carries on the conversation ref names in a
// session, and the harness to launch for it. ref is an id, or the start of a
// recorded one. A recorded conversation goes back to the harness that holds it,
// and naming another in harnessFlag is an error. One vmono has not heard of is
// passed on as it is.
func Resume(c *core.Core, s *core.Session, harnessFlag, ref string) (string, Start, error) {
	conv, err := c.FindConversation(s, ref)
	switch {
	case err != nil:
		return "", Start{}, err
	case conv == nil:
		return harnessFlag, Start{Mode: ModeResume, ID: ref}, nil
	case harnessFlag != "" && harnessFlag != conv.Harness:
		return "", Start{}, fmt.Errorf("conversation %s belongs to %s, not %s", conv.ID, conv.Harness, harnessFlag)
	}
	return conv.Harness, Start{Mode: ModeResume, ID: conv.ID}, nil
}

// startArgs returns the harness arguments that ask for a start, which go
// between its configured arguments and the pass-through ones. newID is the id
// given to a new conversation, or "" when none was.
//
// A new conversation gets an id only when nothing else on the command line
// could be choosing one: pass-through arguments are the user's, and a harness
// refuses an id beside its own flags to continue or resume.
func startArgs(name string, h config.Harness, s Start, extra []string) (args []string, newID string, err error) {
	var template []string
	id := s.ID
	switch s.Mode {
	case ModeNew:
		if len(h.NewArgs) == 0 || len(extra) > 0 || choosesConversation(h) {
			return nil, "", nil
		}
		id = newUUID()
		template, newID = h.NewArgs, id
	case ModeContinue:
		template = h.ContinueArgs
	case ModePick:
		template = h.PickArgs
	case ModeResume:
		if id == "" || strings.HasPrefix(id, "-") {
			return nil, "", fmt.Errorf("%q is not a conversation id", id)
		}
		template = h.ResumeArgs
	}
	if len(template) == 0 {
		what := map[Mode]string{
			ModeContinue: "continue its latest conversation",
			ModeResume:   "resume a conversation by id",
			ModePick:     "show its conversations to pick from",
		}[s.Mode]
		return nil, "", fmt.Errorf("harness %q cannot %s; set its arguments in config.toml", name, what)
	}
	for _, a := range template {
		args = append(args, strings.ReplaceAll(a, config.ConversationArg, id))
	}
	return args, newID, nil
}

// choosesConversation reports whether a harness's configured arguments already
// say which conversation to start with.
func choosesConversation(h config.Harness) bool {
	flags := []string{"-c", "-r"}
	for _, list := range [][]string{h.NewArgs, h.ResumeArgs, h.ContinueArgs, h.PickArgs} {
		for _, a := range list {
			if strings.HasPrefix(a, "-") {
				flag, _, _ := strings.Cut(a, "=")
				flags = append(flags, flag)
			}
		}
	}
	return slices.ContainsFunc(h.Args, func(a string) bool {
		flag, _, _ := strings.Cut(a, "=")
		return slices.Contains(flags, flag)
	})
}

// newUUID returns a random (version 4) UUID. Reading from crypto/rand does not
// fail.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
