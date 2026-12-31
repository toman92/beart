package main

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

// fakeCaller records calls, bumps the version on each one, and fails failOn.
type fakeCaller struct {
	calls   []string
	version int
	failOn  string
}

func (f *fakeCaller) Call(_ context.Context, method string, params, result any) error {
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	f.calls = append(f.calls, method+" "+string(data))
	if method == f.failOn {
		return errors.New("boom")
	}
	f.version++
	result.(*proto.Issue).Version = f.version
	return nil
}

func TestApplyIssueUpdate(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		failOn   string
		calls    []string
		assigned bool
	}{
		{name: "assign", args: []string{"--assignee=bob"}, assigned: true,
			calls: []string{`issue.set_assignee {"issue_id":"X","actor_id":"bob"}`}},
		{name: "unassign with version", args: []string{"--unassign", "--expected-version=3"}, assigned: true,
			calls: []string{`issue.set_assignee {"issue_id":"X","expected_version":3}`}},
		{name: "fields only", args: []string{"--title=a", "--expected-version=3"},
			calls: []string{`issue.update {"issue_id":"X","title":"a","labels":null,"expected_version":3}`}},
		{name: "assign and fields", args: []string{"--title=a", "--assignee=bob"}, assigned: true,
			calls: []string{
				`issue.set_assignee {"issue_id":"X","actor_id":"bob"}`,
				`issue.update {"issue_id":"X","title":"a","labels":null}`}},
		{name: "version carries over to the field update", args: []string{"--clear-description", "--unassign", "--expected-version=3"}, assigned: true,
			calls: []string{
				`issue.set_assignee {"issue_id":"X","expected_version":3}`,
				`issue.update {"issue_id":"X","description":"","labels":null,"expected_version":4}`}},
		{name: "failed assign skips fields", args: []string{"--title=a", "--assignee=bob"}, failOn: proto.MethodIssueSetAssignee,
			calls: []string{`issue.set_assignee {"issue_id":"X","actor_id":"bob"}`}},
		{name: "failed fields report the assignment", args: []string{"--title=a", "--assignee=bob"}, failOn: proto.MethodIssueUpdate, assigned: true,
			calls: []string{
				`issue.set_assignee {"issue_id":"X","actor_id":"bob"}`,
				`issue.update {"issue_id":"X","title":"a","labels":null}`}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseIssueUpdateArgs(append([]string{"X"}, tc.args...))
			if err != nil {
				t.Fatal(err)
			}
			params, err := buildIssueUpdateParams(opts, strings.NewReader(""))
			if err != nil {
				t.Fatal(err)
			}
			c := &fakeCaller{version: 3, failOn: tc.failOn}
			_, assigned, err := applyIssueUpdate(context.Background(), c, opts, params)
			if (err != nil) != (tc.failOn != "") {
				t.Errorf("error = %v", err)
			}
			if assigned != tc.assigned {
				t.Errorf("assigned = %v, want %v", assigned, tc.assigned)
			}
			if !reflect.DeepEqual(c.calls, tc.calls) {
				t.Errorf("calls = %q, want %q", c.calls, tc.calls)
			}
		})
	}
}

func TestFillAssigneeName(t *testing.T) {
	named := &proto.Issue{AssigneeID: ptr("id-1"), AssigneeName: "bob"}
	oldDaemon := &proto.Issue{AssigneeID: ptr("id-1")}
	unassigned := &proto.Issue{}
	fillAssigneeName(named, nil, oldDaemon, unassigned)
	for want, issue := range map[string]*proto.Issue{"bob": named, "id-1": oldDaemon, "Unassigned": unassigned} {
		if issue.AssigneeName != want {
			t.Errorf("AssigneeName = %q, want %q", issue.AssigneeName, want)
		}
	}
}
