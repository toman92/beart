package main

import (
	"encoding/json"
	"errors"
	"flag"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func TestParseIssueAssignArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string // JSON sent to the daemon
	}{
		{"assign", []string{"BRT-1", "actor-1"}, `{"issue_id":"BRT-1","actor_id":"actor-1"}`},
		{"unassign", []string{"BRT-1", "--unassign"}, `{"issue_id":"BRT-1"}`},
		{"unassign before id", []string{"--unassign", "BRT-1"}, `{"issue_id":"BRT-1"}`},
		{"unassign false", []string{"BRT-1", "actor-1", "--unassign=false"}, `{"issue_id":"BRT-1","actor_id":"actor-1"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			params, err := parseIssueAssignArgs(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(params)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("params = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParseIssueAssignArgsErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no args", nil, "missing issue id"},
		{"only unassign", []string{"--unassign"}, "missing issue id"},
		{"empty issue id", []string{"", "actor-1"}, "missing issue id"},
		{"no actor", []string{"BRT-1"}, "missing actor id"},
		{"empty actor", []string{"BRT-1", ""}, "missing actor id"},
		{"actor and unassign", []string{"BRT-1", "actor-1", "--unassign"}, "cannot be combined"},
		{"unassign and actor", []string{"BRT-1", "--unassign", "actor-1"}, "cannot be combined"},
		{"extra argument", []string{"BRT-1", "actor-1", "actor-2"}, `unexpected argument "actor-2"`},
		{"unknown flag", []string{"BRT-1", "--nope"}, "not defined"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseIssueAssignArgs(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want containing %q", err, tc.want)
			}
		})
	}
	if _, err := parseIssueAssignArgs([]string{"--help"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("--help error = %v, want flag.ErrHelp", err)
	}
}

func TestIssueAssigneeDisplay(t *testing.T) {
	actor, empty := "actor-1", ""
	tests := []struct {
		name       string
		assigneeID *string
		want       string
	}{
		{"assigned", &actor, "actor-1"},
		{"nil", nil, "unassigned"},
		{"empty", &empty, "unassigned"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			issue := &proto.Issue{ID: "id-1", IssueKey: "BRT-1", AssigneeID: tc.assigneeID}
			if got := issueGetKV(issue)["Assignee"]; got != tc.want {
				t.Errorf("human Assignee = %q, want %q", got, tc.want)
			}

			data, err := json.Marshal(issueGetJSON{Issue: newIssueJSON(issue), Refs: proto.IssueRefs{ChildCount: 2}})
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Issue map[string]any `json:"issue"`
				Refs  map[string]any `json:"refs"`
			}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if got.Issue["assignee"] != tc.want {
				t.Errorf("JSON assignee = %v, want %q", got.Issue["assignee"], tc.want)
			}
			if _, ok := got.Issue["assignee_id"]; ok != (tc.assigneeID != nil) {
				t.Errorf("JSON assignee_id present = %v, want %v", ok, tc.assigneeID != nil)
			}
			if got.Issue["issue_key"] != "BRT-1" || got.Refs["child_count"] != float64(2) {
				t.Errorf("existing fields changed: %s", data)
			}
		})
	}
}
