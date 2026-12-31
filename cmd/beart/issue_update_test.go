package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

func ptr(s string) *string { return &s }

func checkStringPtr(t *testing.T, field string, got, want *string) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil:
		t.Errorf("%s = nil, want %q", field, *want)
	case want == nil:
		t.Errorf("%s = %q, want nil", field, *got)
	case *got != *want:
		t.Errorf("%s = %q, want %q", field, *got, *want)
	}
}

func TestIssueUpdateParams(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		stdin    string
		title    *string
		desc     *string
		priority *string
		version  int
	}{
		{name: "title only omits description", args: []string{"--title=New"}, title: ptr("New")},
		{name: "space separated values", args: []string{"--title", "New", "--priority", "low"}, title: ptr("New"), priority: ptr("low")},
		{name: "description", args: []string{"--description=text"}, desc: ptr("text")},
		{name: "explicit empty description", args: []string{"--description="}, desc: ptr("")},
		{name: "clear description", args: []string{"--clear-description"}, desc: ptr("")},
		{name: "description multiline verbatim", args: []string{"--description=a\nb\r\nc\n"}, desc: ptr("a\nb\r\nc\n")},
		{name: "description dashes and space", args: []string{"--description=-- x"}, desc: ptr("-- x")},
		{name: "description triple dash", args: []string{"--description=--- not a flag"}, desc: ptr("--- not a flag")},
		{name: "description looks like flag", args: []string{"--description=-x"}, desc: ptr("-x")},
		{name: "title leading dash", args: []string{"--title=-foo"}, title: ptr("-foo")},
		{name: "stdin LF", args: []string{"--description-stdin"}, stdin: "a\n\nb\n", desc: ptr("a\n\nb")},
		{name: "stdin CRLF", args: []string{"--description-stdin"}, stdin: "a\r\nb\r\n", desc: ptr("a\r\nb")},
		{name: "stdin strips only one newline", args: []string{"--description-stdin"}, stdin: "a\n\n", desc: ptr("a\n")},
		{name: "stdin strips only one CRLF", args: []string{"--description-stdin"}, stdin: "a\r\n\r\n", desc: ptr("a\r\n")},
		{name: "stdin no trailing newline", args: []string{"--description-stdin"}, stdin: " a\r", desc: ptr(" a\r")},
		{name: "stdin empty clears", args: []string{"--description-stdin"}, desc: ptr("")},
		{name: "stdin ignored without flag", args: []string{"--title=New"}, stdin: "ignored", title: ptr("New")},
		{name: "expected version", args: []string{"--title=New", "--expected-version=3"}, title: ptr("New"), version: 3},
		{name: "urgent", args: []string{"--priority=urgent"}, priority: ptr("urgent")},
		{name: "high", args: []string{"--priority=high"}, priority: ptr("high")},
		{name: "medium", args: []string{"--priority=medium"}, priority: ptr("medium")},
		{name: "low", args: []string{"--priority=low"}, priority: ptr("low")},
		{name: "none", args: []string{"--priority=none"}, priority: ptr("none")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseIssueUpdateArgs(append([]string{"BRT-1"}, tc.args...))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got, err := buildIssueUpdateParams(opts, strings.NewReader(tc.stdin))
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if got.IssueID != "BRT-1" {
				t.Errorf("IssueID = %q", got.IssueID)
			}
			checkStringPtr(t, "Title", got.Title, tc.title)
			checkStringPtr(t, "Description", got.Description, tc.desc)
			checkStringPtr(t, "Priority", got.Priority, tc.priority)
			if got.ExpectedVersion != tc.version {
				t.Errorf("ExpectedVersion = %d, want %d", got.ExpectedVersion, tc.version)
			}
		})
	}
}

func TestParseIssueUpdateArgsState(t *testing.T) {
	opts, err := parseIssueUpdateArgs([]string{"BRT-1", "--state=done"})
	if err != nil {
		t.Fatal(err)
	}
	checkStringPtr(t, "State", opts.State, ptr("done"))
}

func TestParseIssueUpdateArgsErrors(t *testing.T) {
	const (
		exclusive = "mutually exclusive"
		stateErr  = "--state cannot be combined with --title or --priority. Use 'beart issue state <id> <state>' for state changes."
		validPrio = "valid: urgent, high, medium, low, none"
	)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no id", nil, "missing issue id"},
		{"no fields", []string{"X"}, "no fields to update"},
		{"only expected version", []string{"X", "--expected-version=3"}, "no fields to update"},
		{"false booleans", []string{"X", "--clear-description=false", "--description-stdin=false"}, "no fields to update"},
		{"description and stdin", []string{"X", "--description=a", "--description-stdin"}, exclusive},
		{"empty description and clear", []string{"X", "--description=", "--clear-description"}, exclusive},
		{"stdin and clear", []string{"X", "--description-stdin", "--clear-description"}, exclusive},
		{"version zero", []string{"X", "--title=a", "--expected-version=0"}, "must be >= 1"},
		{"version negative", []string{"X", "--title=a", "--expected-version=-1"}, "must be >= 1"},
		{"version not a number", []string{"X", "--title=a", "--expected-version=abc"}, "invalid value"},
		{"bad priority", []string{"X", "--priority=critical"}, validPrio},
		{"priority case", []string{"X", "--priority=High"}, validPrio},
		{"empty priority", []string{"X", "--priority="}, validPrio},
		{"empty title", []string{"X", "--title="}, "title cannot be empty"},
		{"empty state", []string{"X", "--state="}, "state cannot be empty"},
		{"state and title", []string{"X", "--state=done", "--title=a"}, stateErr},
		{"state and empty title", []string{"X", "--state=done", "--title="}, stateErr},
		{"state and priority", []string{"X", "--state=done", "--priority=low"}, stateErr},
		{"state and description", []string{"X", "--state=done", "--description="}, "--state cannot be combined with --description."},
		{"state and stdin", []string{"X", "--state=done", "--description-stdin"}, "--state cannot be combined with --description-stdin."},
		{"state and clear", []string{"X", "--state=done", "--clear-description"}, "--state cannot be combined with --clear-description."},
		{"state and version", []string{"X", "--state=done", "--expected-version=2"}, "--state cannot be combined with --expected-version."},
		{"assignee and unassign", []string{"X", "--assignee=bob", "--unassign"}, exclusive},
		{"empty assignee", []string{"X", "--assignee="}, "assignee cannot be empty"},
		{"blank assignee", []string{"X", "--assignee= "}, "assignee cannot be empty"},
		{"empty assignee and unassign", []string{"X", "--assignee=", "--unassign"}, exclusive},
		{"unassign false", []string{"X", "--unassign=false"}, "no fields to update"},
		{"assignee version zero", []string{"X", "--assignee=bob", "--expected-version=0"}, "must be >= 1"},
		{"unassign version negative", []string{"X", "--unassign", "--expected-version=-1"}, "must be >= 1"},
		{"state and assignee", []string{"X", "--state=done", "--assignee=bob"}, "--state cannot be combined with --assignee."},
		{"state and unassign", []string{"X", "--state=done", "--unassign"}, "--state cannot be combined with --unassign."},
		{"stray positional", []string{"X", "--title=a", "b", "--expected-version=2"}, `unexpected argument "b"`},
		{"unknown flag", []string{"X", "--labels=a"}, "not defined"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseIssueUpdateArgs(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want containing %q", err, tc.want)
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestBuildIssueUpdateParamsErrors(t *testing.T) {
	opts := issueUpdateOpts{ID: "X", DescriptionStdin: true}
	if _, err := buildIssueUpdateParams(opts, failingReader{}); err == nil {
		t.Error("expected stdin read error")
	}
	if _, err := buildIssueUpdateParams(opts, strings.NewReader("\xff")); err == nil {
		t.Error("expected invalid UTF-8 error")
	}
}

func TestIssueUpdateParamsJSON(t *testing.T) {
	tests := []struct {
		arg  string
		want string
	}{
		{"--clear-description", `{"issue_id":"X","description":"","labels":null}`},
		{"--description=", `{"issue_id":"X","description":"","labels":null}`},
		{"--title=a", `{"issue_id":"X","title":"a","labels":null}`},
	}
	for _, tc := range tests {
		t.Run(tc.arg, func(t *testing.T) {
			opts, err := parseIssueUpdateArgs([]string{"X", tc.arg})
			if err != nil {
				t.Fatal(err)
			}
			params, err := buildIssueUpdateParams(opts, strings.NewReader(""))
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(params)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("JSON = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestFormatIssueUpdateError(t *testing.T) {
	conflict := func(data any) *proto.RPCError {
		return &proto.RPCError{Code: proto.CodeConflict, Message: "version conflict", Data: data}
	}
	notFound := &proto.RPCError{Code: proto.CodeNotFound, Message: "not found"}
	const bare = "E_CONFLICT: version conflict"
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"rpc int", conflict(map[string]any{"current_version": 7}), bare + " (current_version=7)"},
		{"rpc float64", conflict(map[string]any{"current_version": float64(7)}), bare + " (current_version=7)"},
		{"client error", client.AsError(conflict(map[string]any{"current_version": float64(7)})), bare + " (current_version=7)"},
		{"wrapped", fmt.Errorf("call: %w", conflict(map[string]any{"current_version": 7})), bare + " (current_version=7)"},
		{"nil data", conflict(nil), bare},
		{"missing key", conflict(map[string]any{}), bare},
		{"wrong type", conflict(map[string]any{"current_version": "7"}), bare},
		{"validation reason", client.AsError(proto.ErrValidation("actor_id", `unknown assignee "bob"`)), `validation error (actor_id): unknown assignee "bob"`},
		{"other rpc error", notFound, notFound.Error()},
		{"other client error", client.AsError(notFound), client.AsError(notFound).Error()},
		{"plain error", errors.New("dial failed"), "dial failed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatIssueUpdateError(tc.err); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
