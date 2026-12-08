package render

import _ "embed"

// The hooks through which harnesses other than Claude Code, whose plugin has
// its own, tell vmono of their conversations. They are TypeScript where the
// harness loads that, type-checked and tested beside the OpenCode integration
// (integrations/opencode/test/conversation-hooks.test.ts).
var (
	//go:embed plugins/opencode-conversations.ts
	openCodeConversations string
	//go:embed plugins/pi-conversations.ts
	piConversations string
)

// codexHooks is Codex's project hook file. Codex runs a hook only once the user
// has reviewed it, and asks again when it changes, so it must stay the same
// from one render to the next.
const codexHooks = `{
  "hooks": {
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "vmono hook session-start --tool codex",
            "timeout": 20
          }
        ]
      }
    ]
  }
}
`

// Where each harness looks for its hooks, from the session root. OpenCode's is
// a directory with an index, the form of local plugin it documents.
const (
	codexHooksPath            = ".codex/hooks.json"
	openCodeConversationsPath = ".opencode/plugins/vmono-conversations/index.ts"
	piConversationsPath       = ".pi/extensions/vmono-conversations.ts"
)

// writeConversationHooks writes the hooks the configured harnesses need.
// OpenCode 1 has another plugin API and gets none.
func writeConversationHooks(w *writer, opts Options) error {
	for _, f := range []struct {
		wanted        bool
		path, content string
	}{
		{opts.CodexHooks, codexHooksPath, codexHooks},
		{opts.PiExtension, piConversationsPath, piConversations},
		{opts.has(AdapterOpenCode) && opts.OpenCodeV2, openCodeConversationsPath, openCodeConversations},
	} {
		if !f.wanted {
			continue
		}
		if err := w.file(f.path, f.content); err != nil {
			return err
		}
	}
	return nil
}
