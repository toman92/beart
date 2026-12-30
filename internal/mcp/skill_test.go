package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBeartSkillCoversAllTools fails when an MCP tool is registered but not
// documented in the agent skill. Keeps skills/beart in sync with code.
func TestBeartSkillCoversAllTools(t *testing.T) {
	root := filepath.Join("..", "..", "skills", "beart")
	var docs strings.Builder
	for _, p := range []string{"SKILL.md", filepath.Join("references", "tools.md")} {
		b, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		docs.Write(b)
	}
	text := docs.String()

	names := RegisteredToolNames()
	if len(names) != 31 {
		t.Fatalf("expected 31 registered tools, got %d", len(names))
	}
	for _, name := range names {
		if !strings.Contains(text, "`"+name+"`") {
			t.Errorf("tool %q is registered but not documented in skills/beart", name)
		}
	}
}
