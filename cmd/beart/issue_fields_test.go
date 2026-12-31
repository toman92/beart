package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

func TestParseIssueUpdateNewFlags(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		due       *string
		iteration *string
		add       []string
		remove    []string
		version   int
	}{
		{name: "due", args: []string{"--due=2026-07-01"}, due: ptr("2026-07-01")},
		{name: "due space", args: []string{"--due", "2026-12-31"}, due: ptr("2026-12-31")},
		{name: "clear due", args: []string{"--clear-due"}, due: ptr("")},
		{name: "iteration id", args: []string{"--iteration=01916d52-3e8a-7e2a-bc4f-9a2b1c3d4e5f"}, iteration: ptr("01916d52-3e8a-7e2a-bc4f-9a2b1c3d4e5f")},
		{name: "iteration name", args: []string{"--iteration=Sprint 14"}, iteration: ptr("Sprint 14")},
		{name: "clear iteration", args: []string{"--clear-iteration"}, iteration: ptr("")},
		{name: "add label once", args: []string{"--add-label=bug"}, add: []string{"bug"}},
		{name: "add label repeatable", args: []string{"--add-label=bug", "--add-label", "cli"}, add: []string{"bug", "cli"}},
		{name: "remove label repeatable", args: []string{"--remove-label=bug", "--remove-label=docs"}, remove: []string{"bug", "docs"}},
		{name: "add and remove", args: []string{"--add-label=bug", "--remove-label=docs"}, add: []string{"bug"}, remove: []string{"docs"}},
		{name: "expected version with due", args: []string{"--due=2026-07-01", "--expected-version=4"}, due: ptr("2026-07-01"), version: 4},
		{name: "combined fields", args: []string{"--title=New", "--due=2026-07-01", "--iteration=Sprint 14", "--add-label=bug", "--expected-version=2"},
			due: ptr("2026-07-01"), iteration: ptr("Sprint 14"), add: []string{"bug"}, version: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseIssueUpdateArgs(append([]string{"BRT-1"}, tc.args...))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			checkStringPtr(t, "Due", opts.Due, tc.due)
			checkStringPtr(t, "Iteration", opts.Iteration, tc.iteration)
			if strings.Join(opts.AddLabels, ",") != strings.Join(tc.add, ",") {
				t.Errorf("AddLabels = %v, want %v", opts.AddLabels, tc.add)
			}
			if strings.Join(opts.RemoveLabels, ",") != strings.Join(tc.remove, ",") {
				t.Errorf("RemoveLabels = %v, want %v", opts.RemoveLabels, tc.remove)
			}
			if opts.ExpectedVersion != tc.version {
				t.Errorf("ExpectedVersion = %d, want %d", opts.ExpectedVersion, tc.version)
			}
			params, err := buildIssueUpdateParams(opts, strings.NewReader(""))
			if err != nil {
				t.Fatal(err)
			}
			checkStringPtr(t, "DueDate", params.DueDate, tc.due)
			checkStringPtr(t, "IterationID", params.IterationID, tc.iteration)
			if params.ExpectedVersion != tc.version {
				t.Errorf("params.ExpectedVersion = %d, want %d", params.ExpectedVersion, tc.version)
			}
		})
	}
}

func TestParseIssueUpdateNewFlagErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"due and clear", []string{"X", "--due=2026-07-01", "--clear-due"}, "mutually exclusive"},
		{"iteration and clear", []string{"X", "--iteration=Sprint", "--clear-iteration"}, "mutually exclusive"},
		{"bad date", []string{"X", "--due=07/01/2026"}, "YYYY-MM-DD"},
		{"impossible date", []string{"X", "--due=2026-02-31"}, "YYYY-MM-DD"},
		{"empty due", []string{"X", "--due="}, "clear-due"},
		{"empty iteration", []string{"X", "--iteration="}, "clear-iteration"},
		{"empty add label", []string{"X", "--add-label="}, "cannot be empty"},
		{"empty remove label", []string{"X", "--remove-label="}, "cannot be empty"},
		{"state and due", []string{"X", "--state=done", "--due=2026-07-01"}, "--state cannot be combined with --due."},
		{"state and add label", []string{"X", "--state=done", "--add-label=bug"}, "--state cannot be combined with --add-label."},
		{"clear due false only", []string{"X", "--clear-due=false"}, "no fields to update"},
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

type stubCaller struct {
	issue      proto.Issue
	labels     []*proto.Label
	projLabels []proto.Label
	iterations []proto.Iteration
	calls      []string
}

func (s *stubCaller) Call(_ context.Context, method string, params, result any) error {
	data, _ := json.Marshal(params)
	s.calls = append(s.calls, method+" "+string(data))
	switch method {
	case proto.MethodIssueGet:
		*(result.(*proto.IssueGetResult)) = proto.IssueGetResult{
			Issue: &s.issue,
			Refs:  proto.IssueRefs{Labels: s.labels},
		}
	case proto.MethodLabelList:
		page := result.(*proto.PageResponse[proto.Label])
		page.Items = s.projLabels
	case proto.MethodIterationList:
		page := result.(*proto.PageResponse[proto.Iteration])
		page.Items = s.iterations
	case proto.MethodIterationGet:
		id := params.(proto.IterationGetParams).IterationID
		for _, it := range s.iterations {
			if it.ID == id {
				*(result.(*proto.Iteration)) = it
				return nil
			}
		}
		return proto.ErrNotFound("iteration", id)
	}
	return nil
}

func TestResolveIssueUpdateLabelsAndIteration(t *testing.T) {
	labelBug := proto.Label{ID: "11111111-1111-7111-8111-111111111111", Name: "bug", ProjectID: "proj"}
	labelCLI := proto.Label{ID: "22222222-2222-7222-8222-222222222222", Name: "cli", ProjectID: "proj"}
	iter := proto.Iteration{ID: "33333333-3333-7333-8333-333333333333", Name: "Sprint 14", ProjectID: "proj"}
	c := &stubCaller{
		issue:      proto.Issue{ID: "iss", ProjectID: "proj"},
		labels:     []*proto.Label{&labelCLI},
		projLabels: []proto.Label{labelBug, labelCLI},
		iterations: []proto.Iteration{iter},
	}

	opts, err := parseIssueUpdateArgs([]string{"BRT-1", "--iteration=Sprint 14", "--add-label=bug", "--remove-label=cli", "--due=2026-07-01"})
	if err != nil {
		t.Fatal(err)
	}
	params, err := buildIssueUpdateParams(opts, strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := resolveIssueUpdate(context.Background(), c, opts, &params); err != nil {
		t.Fatal(err)
	}
	if params.IterationID == nil || *params.IterationID != iter.ID {
		t.Fatalf("IterationID = %v, want %s", params.IterationID, iter.ID)
	}
	if len(params.Labels) != 1 || params.Labels[0] != labelBug.ID {
		t.Fatalf("Labels = %v, want [%s]", params.Labels, labelBug.ID)
	}
}

func TestResolveIssueUpdateUnknownLabelAndIteration(t *testing.T) {
	c := &stubCaller{
		issue:      proto.Issue{ID: "iss", ProjectID: "proj"},
		projLabels: []proto.Label{{ID: "11111111-1111-7111-8111-111111111111", Name: "bug", ProjectID: "proj"}},
		iterations: []proto.Iteration{{ID: "33333333-3333-7333-8333-333333333333", Name: "Sprint 14", ProjectID: "proj"}},
	}
	opts, err := parseIssueUpdateArgs([]string{"BRT-1", "--add-label=missing"})
	if err != nil {
		t.Fatal(err)
	}
	params, _ := buildIssueUpdateParams(opts, strings.NewReader(""))
	if err := resolveIssueUpdate(context.Background(), c, opts, &params); err == nil || !strings.Contains(err.Error(), `unknown label "missing"`) {
		t.Fatalf("label error = %v", err)
	}

	opts, err = parseIssueUpdateArgs([]string{"BRT-1", "--iteration=Nope"})
	if err != nil {
		t.Fatal(err)
	}
	params, _ = buildIssueUpdateParams(opts, strings.NewReader(""))
	if err := resolveIssueUpdate(context.Background(), c, opts, &params); err == nil || !strings.Contains(err.Error(), `unknown iteration "Nope"`) {
		t.Fatalf("iteration error = %v", err)
	}
}

func TestApplyIssueUpdateDueIsSingleWrite(t *testing.T) {
	opts, err := parseIssueUpdateArgs([]string{"X", "--due=2026-07-01", "--clear-iteration"})
	if err != nil {
		t.Fatal(err)
	}
	params, err := buildIssueUpdateParams(opts, strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeCaller{version: 3}
	if _, _, err := applyIssueUpdate(context.Background(), c, opts, params); err != nil {
		t.Fatal(err)
	}
	if len(c.calls) != 1 || !strings.Contains(c.calls[0], `"due_date":"2026-07-01"`) || !strings.Contains(c.calls[0], `"iteration_id":""`) {
		t.Fatalf("calls = %q", c.calls)
	}
}
