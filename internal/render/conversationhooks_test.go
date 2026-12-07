package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestWriteConversationHooks checks that each harness's hook is written only
// when it is configured, and that rendering again changes nothing.
func TestWriteConversationHooks(t *testing.T) {
	all := []string{codexHooksPath, openCodeConversationsPath, piConversationsPath}
	for name, c := range map[string]struct {
		opts Options
		want []string
	}{
		"none":        {Options{Adapters: []string{AdapterAgentSkills}}, nil},
		"opencode 1":  {Options{Adapters: []string{AdapterOpenCode}}, nil},
		"every other": {Options{Adapters: []string{AdapterOpenCode}, OpenCodeV2: true, CodexHooks: true, PiExtension: true}, all},
	} {
		t.Run(name, func(t *testing.T) {
			w := &writer{dir: t.TempDir()}
			if err := writeConversationHooks(w, c.opts); err != nil {
				t.Fatal(err)
			}
			got := slices.Sorted(slices.Values(w.changed))
			if !slices.Equal(got, c.want) {
				t.Errorf("wrote %q, want %q", got, c.want)
			}
			w.changed = nil
			if err := writeConversationHooks(w, c.opts); err != nil || len(w.changed) != 0 {
				t.Errorf("rendering again changed %q: %v", w.changed, err)
			}
			if data, err := os.ReadFile(filepath.Join(w.dir, codexHooksPath)); err == nil && !json.Valid(data) {
				t.Errorf("%s is not JSON", codexHooksPath)
			}
		})
	}
}
