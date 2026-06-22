package mcp

import (
	"sort"

	"github.com/toman92/beart/internal/proto"
)

// RegisteredToolNames returns sorted MCP tool names (31 tools).
func RegisteredToolNames() []string {
	s := NewServer()
	RegisterTools(s)
	names := make([]string, 0, len(s.tools))
	for name := range s.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ToolAccess describes capability visibility for one tool.
type ToolAccess struct {
	Name             string `json:"name"`
	CapabilityMethod string `json:"capability_method,omitempty"`
	Callable         bool   `json:"callable"`
}

// ToolAccessForActor lists every tool and whether the actor may call it.
func ToolAccessForActor(caps proto.CapabilitySet) []ToolAccess {
	s := NewServer()
	RegisterTools(s)
	out := make([]ToolAccess, 0, len(s.tools))
	for _, t := range s.tools {
		callable := t.CapabilityMethod == "" || caps.IsAllowed(t.CapabilityMethod)
		out = append(out, ToolAccess{
			Name:             t.Definition.Name,
			CapabilityMethod: t.CapabilityMethod,
			Callable:         callable,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
