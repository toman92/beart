package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/toman92/beart/internal/proto"
)

type issueListOpts struct {
	ProjectID  string
	State      string
	AssigneeID string
	Limit      int
	Cursor     string
	Sort       string
	Order      string
}

// issueListJSON keeps the historical object shape {items, next_cursor}.
// next_cursor is a string while more pages exist and JSON null on the last page.
type issueListPageJSON struct {
	Items      []proto.Issue `json:"items"`
	NextCursor *string       `json:"next_cursor"`
}

func parseIssueListArgs(args []string) (issueListOpts, error) {
	fs := flag.NewFlagSet("issue list", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder))
	projectID := fs.String("project", "", "filter by project ID")
	state := fs.String("state", "", "filter by state")
	assigneeID := fs.String("assignee", "", "filter by assignee ID")
	limit := fs.Int("limit", 50, "max results (1-200)")
	cursor := fs.String("cursor", "", "pagination cursor from the previous page's next_cursor")
	sortField := fs.String("sort", "", "sort field: state_importance, updated_at, created_at, priority, due_date, sequence_number")
	order := fs.String("order", "", "sort order: asc or desc")
	if err := fs.Parse(args); err != nil {
		return issueListOpts{}, err
	}
	if fs.NArg() != 0 {
		return issueListOpts{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	opts := issueListOpts{
		ProjectID:  *projectID,
		State:      *state,
		AssigneeID: *assigneeID,
		Limit:      *limit,
		Cursor:     *cursor,
		Sort:       *sortField,
		Order:      *order,
	}
	if opts.Sort != "" && !proto.ValidIssueListSort(opts.Sort) {
		return issueListOpts{}, fmt.Errorf("unknown --sort %q (valid: state_importance, updated_at, created_at, priority, due_date, sequence_number)", opts.Sort)
	}
	if opts.Order != "" && !proto.ValidIssueListOrder(opts.Order) {
		return issueListOpts{}, fmt.Errorf("unknown --order %q (valid: asc, desc)", opts.Order)
	}
	return opts, nil
}

func issueListParams(opts issueListOpts, _ string) proto.IssueListParams {
	params := proto.IssueListParams{
		PageRequest: proto.PageRequest{
			Limit:  opts.Limit,
			Cursor: opts.Cursor,
			Sort:   opts.Sort,
			Order:  opts.Order,
		},
	}
	if opts.ProjectID != "" {
		params.Filter.ProjectID = opts.ProjectID
	}
	if opts.State != "" {
		params.Filter.State = opts.State
	}
	if opts.AssigneeID != "" {
		params.Filter.AssigneeID = opts.AssigneeID
	}
	return params
}

func issueListJSON(result proto.PageResponse[proto.Issue]) issueListPageJSON {
	items := result.Items
	if items == nil {
		items = []proto.Issue{}
	}
	out := issueListPageJSON{Items: items}
	if result.NextCursor != "" {
		c := result.NextCursor
		out.NextCursor = &c
	}
	return out
}
