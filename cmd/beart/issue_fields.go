package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/toman92/beart/internal/proto"
)

func validateCLIDueDate(due string) error {
	if due == "" {
		return fmt.Errorf("due date cannot be empty (use --clear-due to clear it)")
	}
	parsed, err := time.Parse("2006-01-02", due)
	if err != nil || parsed.Format("2006-01-02") != due {
		return fmt.Errorf("invalid due date %q (want YYYY-MM-DD)", due)
	}
	return nil
}

func checkLabelFlagValues(values []string, flagName string) error {
	for _, v := range values {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s cannot be empty", flagName)
		}
	}
	return nil
}

func issueUpdateHasFields(params proto.IssueUpdateParams) bool {
	return params.Title != nil || params.Description != nil || params.Priority != nil ||
		params.DueDate != nil || params.IterationID != nil || params.Labels != nil
}

func looksLikeUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
				return false
			}
		}
	}
	return true
}

// resolveIssueUpdate turns --iteration names and --add-label/--remove-label
// into the IDs issue.update expects. Reads happen first so a bad name fails
// before any write. Labels are applied as a replacement set on the same
// issue.update call as due/iteration/title, so the command stays one write
// unless --assignee/--unassign is also set (those still use issue.set_assignee).
func resolveIssueUpdate(ctx context.Context, c rpcCaller, opts issueUpdateOpts, params *proto.IssueUpdateParams) error {
	needIssue := (opts.Iteration != nil && *opts.Iteration != "") || len(opts.AddLabels) > 0 || len(opts.RemoveLabels) > 0
	if !needIssue {
		return nil
	}

	var got proto.IssueGetResult
	if err := c.Call(ctx, proto.MethodIssueGet, proto.IssueGetParams{IssueID: opts.ID}, &got); err != nil {
		return err
	}
	if got.Issue == nil {
		return fmt.Errorf("issue %s not found", opts.ID)
	}

	if opts.Iteration != nil && *opts.Iteration != "" {
		id, err := resolveIterationRef(ctx, c, got.Issue.ProjectID, *opts.Iteration)
		if err != nil {
			return err
		}
		params.IterationID = &id
	}

	if len(opts.AddLabels) == 0 && len(opts.RemoveLabels) == 0 {
		return nil
	}

	projectLabels, err := listProjectLabels(ctx, c, got.Issue.ProjectID)
	if err != nil {
		return err
	}
	current := map[string]struct{}{}
	for _, l := range got.Refs.Labels {
		if l != nil {
			current[l.ID] = struct{}{}
		}
	}
	for _, l := range got.Issue.Labels {
		if l != nil {
			current[l.ID] = struct{}{}
		}
	}

	addIDs, err := resolveLabelRefs(projectLabels, opts.AddLabels)
	if err != nil {
		return err
	}
	removeIDs, err := resolveLabelRefs(projectLabels, opts.RemoveLabels)
	if err != nil {
		return err
	}
	remove := map[string]struct{}{}
	for _, id := range removeIDs {
		remove[id] = struct{}{}
	}
	for _, id := range addIDs {
		if _, clash := remove[id]; clash {
			return fmt.Errorf("label %q cannot be both added and removed", id)
		}
		current[id] = struct{}{}
	}
	for id := range remove {
		delete(current, id)
	}
	ids := make([]string, 0, len(current))
	for id := range current {
		ids = append(ids, id)
	}
	params.Labels = ids
	return nil
}

func resolveIterationRef(ctx context.Context, c rpcCaller, projectID, ref string) (string, error) {
	if looksLikeUUID(ref) {
		var it proto.Iteration
		if err := c.Call(ctx, proto.MethodIterationGet, proto.IterationGetParams{IterationID: ref}, &it); err != nil {
			return "", fmt.Errorf("unknown iteration %q", ref)
		}
		if it.ProjectID != projectID {
			return "", fmt.Errorf("iteration %q does not belong to this issue's project", ref)
		}
		return it.ID, nil
	}
	var page proto.PageResponse[proto.Iteration]
	if err := c.Call(ctx, proto.MethodIterationList, proto.IterationListParams{ProjectID: projectID}, &page); err != nil {
		return "", err
	}
	var matches []proto.Iteration
	for _, it := range page.Items {
		if it.Name == ref {
			matches = append(matches, it)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("unknown iteration %q", ref)
	case 1:
		return matches[0].ID, nil
	default:
		return "", fmt.Errorf("iteration name %q is ambiguous; use the iteration ID", ref)
	}
}

func listProjectLabels(ctx context.Context, c rpcCaller, projectID string) ([]proto.Label, error) {
	var page proto.PageResponse[proto.Label]
	if err := c.Call(ctx, proto.MethodLabelList, proto.LabelListParams{
		ProjectID:   projectID,
		PageRequest: proto.PageRequest{Limit: 200},
	}, &page); err != nil {
		return nil, err
	}
	return page.Items, nil
}

func resolveLabelRefs(projectLabels []proto.Label, refs []string) ([]string, error) {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		id, err := resolveOneLabel(projectLabels, ref)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func resolveOneLabel(projectLabels []proto.Label, ref string) (string, error) {
	if looksLikeUUID(ref) {
		for _, l := range projectLabels {
			if l.ID == ref {
				return l.ID, nil
			}
		}
		return "", fmt.Errorf("unknown label %q", ref)
	}
	want := strings.ToLower(strings.TrimSpace(ref))
	var matches []proto.Label
	for _, l := range projectLabels {
		if strings.ToLower(l.Name) == want {
			matches = append(matches, l)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("unknown label %q", ref)
	case 1:
		return matches[0].ID, nil
	default:
		return "", fmt.Errorf("label name %q is ambiguous; use the label ID", ref)
	}
}

func handleIssueRestore(args []string, jsonOut bool) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: beart issue restore <id>")
		os.Exit(2)
	}
	id := args[0]

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	var result proto.Issue
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.Call(ctx, proto.MethodIssueRestore, proto.IssueRestoreParams{IssueID: id}, &result); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatIssueUpdateError(err))
		os.Exit(1)
	}
	fillAssigneeName(&result)

	if jsonOut {
		printJSON(result)
		return
	}
	fmt.Printf("Issue %s restored.\n", result.IssueKey)
}

func handleIssueDeleted(args []string, jsonOut bool) {
	fs := flag.NewFlagSet("issue deleted", flag.ContinueOnError)
	projectID := fs.String("project", "", "filter by project ID or identifier")
	limit := fs.Int("limit", 50, "max results (1-200)")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	c, err := connectDaemon()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	want := *limit
	if want <= 0 || want > 200 {
		want = 50
	}

	filter := proto.Filter{Deleted: true}
	if *projectID != "" {
		var project proto.Project
		if err := c.Call(ctx, proto.MethodProjectGet, proto.ProjectGetParams{ProjectID: *projectID}, &project); err != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", formatIssueUpdateError(err))
			os.Exit(1)
		}
		filter.ProjectID = project.ID
	}

	var deleted []proto.Issue
	cursor := ""
	for len(deleted) < want {
		params := proto.IssueListParams{
			PageRequest: proto.PageRequest{Limit: 200, Cursor: cursor, Filter: filter},
		}
		var page proto.PageResponse[proto.Issue]
		if err := c.Call(ctx, proto.MethodIssueList, params, &page); err != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", formatIssueUpdateError(err))
			os.Exit(1)
		}
		for _, issue := range page.Items {
			if issue.DeletedAt != nil && *issue.DeletedAt != "" {
				deleted = append(deleted, issue)
				if len(deleted) == want {
					break
				}
			}
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	for i := range deleted {
		fillAssigneeName(&deleted[i])
	}

	result := proto.PageResponse[proto.Issue]{Items: deleted}
	if jsonOut {
		printJSON(result)
		return
	}
	printTable(
		[]string{"Key", "Title", "State", "Deleted"},
		collect(deleted, func(i proto.Issue) []string {
			deletedAt := ""
			if i.DeletedAt != nil {
				deletedAt = *i.DeletedAt
			}
			return []string{i.IssueKey, i.Title, i.State, deletedAt}
		}),
	)
}
