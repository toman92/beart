package proto

import "strings"

type CapabilitySet struct {
	Allow []string `json:"allow,omitempty"`
	Deny  []string `json:"deny,omitempty"`
}

func AllCapabilities() CapabilitySet {
	return CapabilitySet{Allow: []string{"*"}}
}

func DefaultAgentCapabilities() CapabilitySet {
	return CapabilitySet{
		Allow: []string{
			"issue.*", "dependency.*", "comment.*", "label.*",
			"search.*", "iteration.*", "project.get", "project.list",
			"audit.list_activities",
		},
		Deny: []string{
			"project.delete", "project.restore",
			"issue.delete", "issue.restore", "issue.reparent",
			"agent.*", "daemon.*", "audit.verify",
		},
	}
}

func (c CapabilitySet) IsAllowed(method string) bool {
	for _, d := range c.Deny {
		if methodMatches(d, method) {
			return false
		}
	}
	for _, a := range c.Allow {
		if methodMatches(a, method) {
			return true
		}
	}
	return false
}

func methodMatches(pattern, method string) bool {
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, ".*") {
		prefix := pattern[:len(pattern)-1]
		return strings.HasPrefix(method, prefix)
	}
	return pattern == method
}
