package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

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
	Label      string
	Priority   string
	Iteration  string
	DueSoon    bool
	Overdue    bool
	Blocked    bool
	Mine       bool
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
	label := fs.String("label", "", "filter by label name (same as the TUI label quick filter)")
	priority := fs.String("priority", "", "filter by priority: urgent, high, medium, low, none")
	iteration := fs.String("iteration", "", "filter by iteration ID")
	dueSoon := fs.Bool("due-soon", false, "issues due in the next 7 days (TUI f d)")
	overdue := fs.Bool("overdue", false, "issues with a due date before today UTC (TUI f D)")
	blocked := fs.Bool("blocked", false, "issues that have a blocking dependency (TUI f b)")
	mine := fs.Bool("mine", false, "issues assigned to the current actor (TUI g m / f a)")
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
		Label:      *label,
		Priority:   *priority,
		Iteration:  *iteration,
		DueSoon:    *dueSoon,
		Overdue:    *overdue,
		Blocked:    *blocked,
		Mine:       *mine,
	}
	if opts.Sort != "" && !proto.ValidIssueListSort(opts.Sort) {
		return issueListOpts{}, fmt.Errorf("unknown --sort %q (valid: state_importance, updated_at, created_at, priority, due_date, sequence_number)", opts.Sort)
	}
	if opts.Order != "" && !proto.ValidIssueListOrder(opts.Order) {
		return issueListOpts{}, fmt.Errorf("unknown --order %q (valid: asc, desc)", opts.Order)
	}
	if opts.Priority != "" && !validIssuePriority(opts.Priority) {
		return issueListOpts{}, fmt.Errorf("unknown --priority %q (valid: urgent, high, medium, low, none)", opts.Priority)
	}
	if opts.DueSoon && opts.Overdue {
		return issueListOpts{}, fmt.Errorf("--due-soon and --overdue cannot be combined")
	}
	return opts, nil
}

func validIssuePriority(priority string) bool {
	switch priority {
	case proto.PriorityUrgent, proto.PriorityHigh, proto.PriorityMedium, proto.PriorityLow, proto.PriorityNone:
		return true
	default:
		return false
	}
}

// dueDateBounds matches the TUI quick filters: UTC calendar dates, with the
// daemon's exclusive due_after / due_before comparisons.
func dueDateBounds(now time.Time, dueSoon, overdue bool) (dueAfter, dueBefore string) {
	today := now.UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if overdue {
		return "", today.Format("2006-01-02")
	}
	if dueSoon {
		after := today.AddDate(0, 0, -1)
		before := today.AddDate(0, 0, 8)
		return after.Format("2006-01-02"), before.Format("2006-01-02")
	}
	return "", ""
}

func issueListParams(opts issueListOpts, actorID string) (proto.IssueListParams, error) {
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
	assignee := opts.AssigneeID
	if opts.Mine {
		if actorID == "" {
			return proto.IssueListParams{}, fmt.Errorf("--mine requires an authenticated actor")
		}
		if assignee != "" && assignee != actorID {
			return proto.IssueListParams{}, fmt.Errorf("--mine cannot be combined with a different --assignee")
		}
		assignee = actorID
	}
	if assignee != "" {
		params.Filter.AssigneeID = assignee
	}
	if opts.Label != "" {
		params.Filter.LabelKey = opts.Label
	}
	if opts.Priority != "" {
		params.Filter.Priority = opts.Priority
	}
	if opts.Iteration != "" {
		params.Filter.IterationID = opts.Iteration
	}
	if opts.Blocked {
		blocked := true
		params.Filter.BlockedBy = &blocked
	}
	dueAfter, dueBefore := dueDateBounds(time.Now(), opts.DueSoon, opts.Overdue)
	if dueAfter != "" {
		params.Filter.DueAfter = dueAfter
	}
	if dueBefore != "" {
		params.Filter.DueBefore = dueBefore
	}
	return params, nil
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
