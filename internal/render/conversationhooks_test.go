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
		"none":           {Options{Adapters: []string{AdapterAgentSkills}}, nil},
		"opencode 1":     {Options{Adapters: []string{AdapterOpenCode}, OpenCodeConversations: true}, nil},
		"opencode 2 off": {Options{Adapters: []string{AdapterOpenCode}, OpenCodeV2: true}, nil},
		"every other":    {Options{Adapters: []string{AdapterOpenCode}, OpenCodeV2: true, OpenCodeConversations: true, CodexHooks: true, PiExtension: true}, all},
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

// TestOpenCodeConversationsOptOut checks that turning the option off removes
// the plugin an earlier render wrote, and the plugins directory it leaves
// empty, but neither another plugin of the user's nor the skills.
func TestOpenCodeConversationsOptOut(t *testing.T) {
	w := &writer{dir: t.TempDir()}
	on := Options{Adapters: []string{AdapterOpenCode}, OpenCodeV2: true, OpenCodeConversations: true}
	off := on
	off.OpenCodeConversations = false
	skill := filepath.Join(w.dir, ".opencode", "skills", "vmono", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skill, []byte("skill"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := writeConversationHooks(w, on); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.abs(openCodeConversationsPath)); err != nil {
		t.Fatalf("plugin not written: %v", err)
	}
	if err := writeConversationHooks(w, off); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{openCodeConversationsDir, openCodePluginsDir} {
		if _, err := os.Stat(w.abs(gone)); !os.IsNotExist(err) {
			t.Errorf("%s still exists: %v", gone, err)
		}
	}
	if _, err := os.Stat(skill); err != nil {
		t.Errorf("skill removed: %v", err)
	}

	own := filepath.Join(w.dir, openCodePluginsDir, "mine.ts")
	if err := writeConversationHooks(w, on); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeConversationHooks(w, off); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(own); err != nil {
		t.Errorf("the user's own plugin was removed: %v", err)
	}
}
