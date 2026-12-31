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

const issueDepUsage = `usage: beart issue dep list ISSUE
       beart issue dep add ISSUE --blocked-by OTHER
       beart issue dep remove ISSUE --blocked-by OTHER
  --blocked-by OTHER means ISSUE is blocked by OTHER (OTHER blocks ISSUE)`

type issueDepRefJSON struct {
	ID       string `json:"id"`
	IssueKey string `json:"issue_key"`
	Title    string `json:"title"`
	State    string `json:"state"`
}

type issueDepListJSON struct {
	IssueID   string            `json:"issue_id"`
	IssueKey  string            `json:"issue_key"`
	BlockedBy []issueDepRefJSON `json:"blocked_by"`
	Blocking  []issueDepRefJSON `json:"blocking"`
}

type issueDepEdgeJSON struct {
	IssueID          string `json:"issue_id"`
	IssueKey         string `json:"issue_key"`
	BlockedByID      string `json:"blocked_by_id"`
	BlockedByKey     string `json:"blocked_by_key"`
	BlockingIssueID  string `json:"blocking_issue_id"`
	BlockingIssueKey string `json:"blocking_issue_key"`
	BlockedIssueID   string `json:"blocked_issue_id"`
	BlockedIssueKey  string `json:"blocked_issue_key"`
}

func parseIssueDepListArgs(args []string) (string, error) {
	fs := flag.NewFlagSet("issue dep list", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder))
	issueID, flagArgs := splitLeadingIssue(args)
	if err := fs.Parse(flagArgs); err != nil {
		return "", err
	}
	if issueID == "" {
		if fs.NArg() != 1 {
			return "", fmt.Errorf("%s", issueDepUsage)
		}
		issueID = fs.Arg(0)
	} else if fs.NArg() != 0 {
		return "", fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return issueID, nil
}

func parseIssueDepEdgeArgs(cmd string, args []string) (issueID, blockedBy string, err error) {
	fs := flag.NewFlagSet("issue dep "+cmd, flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder))
	blockedByFlag := fs.String("blocked-by", "", "issue that blocks ISSUE (ISSUE is blocked by this issue)")
	issueID, flagArgs := splitLeadingIssue(args)
	if err := fs.Parse(flagArgs); err != nil {
		return "", "", err
	}
	if issueID == "" {
		if fs.NArg() == 0 {
			return "", "", fmt.Errorf("%s", issueDepUsage)
		}
		issueID = fs.Arg(0)
		if fs.NArg() > 1 {
			return "", "", fmt.Errorf("unexpected argument %q", fs.Arg(1))
		}
	} else if fs.NArg() != 0 {
		return "", "", fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if *blockedByFlag == "" {
		return "", "", fmt.Errorf("--blocked-by is required: ISSUE is blocked by OTHER")
	}
	return issueID, *blockedByFlag, nil
}

func depRef(issue proto.Issue) issueDepRefJSON {
	return issueDepRefJSON{
		ID:       issue.ID,
		IssueKey: issue.IssueKey,
		Title:    issue.Title,
		State:    issue.State,
	}
}

func depRefs(issues []*proto.Issue) []issueDepRefJSON {
	out := make([]issueDepRefJSON, 0, len(issues))
	for _, issue := range issues {
		if issue == nil {
			continue
		}
		out = append(out, depRef(*issue))
	}
	return out
}

func handleIssueDep(args []string, jsonOut bool) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, issueDepUsage)
		os.Exit(2)
	}
	switch args[0] {
	case "list":
		handleIssueDepList(args[1:], jsonOut)
	case "add":
		handleIssueDepAdd(args[1:], jsonOut)
	case "remove":
		handleIssueDepRemove(args[1:], jsonOut)
	default:
		fmt.Fprintf(os.Stderr, "unknown issue dep subcommand: %s\n", args[0])
		fmt.Fprintln(os.Stderr, issueDepUsage)
		os.Exit(2)
	}
}

func handleIssueDepList(args []string, jsonOut bool) {
	issueID, err := parseIssueDepListArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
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

	var issue proto.IssueGetResult
	if err := c.Call(ctx, proto.MethodIssueGet, proto.IssueGetParams{IssueID: issueID}, &issue); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatCLIError(err))
		os.Exit(1)
	}
	if issue.Issue == nil {
		fmt.Fprintln(os.Stderr, "error: issue not found")
		os.Exit(1)
	}
	var deps proto.DependencyListResult
	if err := c.Call(ctx, proto.MethodDependencyList, proto.DependencyListParams{IssueID: issue.Issue.ID}, &deps); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatCLIError(err))
		os.Exit(1)
	}

	out := issueDepListJSON{
		IssueID:   issue.Issue.ID,
		IssueKey:  issue.Issue.IssueKey,
		BlockedBy: depRefs(deps.BlockedBy),
		Blocking:  depRefs(deps.Blocking),
	}
	if jsonOut {
		printJSON(out)
		return
	}
	fmt.Printf("%s blocked by:\n", out.IssueKey)
	if len(out.BlockedBy) == 0 {
		fmt.Println("  (none)")
	}
	for _, ref := range out.BlockedBy {
		fmt.Printf("  %s %s\n", ref.IssueKey, ref.Title)
	}
	fmt.Printf("%s blocking:\n", out.IssueKey)
	if len(out.Blocking) == 0 {
		fmt.Println("  (none)")
	}
	for _, ref := range out.Blocking {
		fmt.Printf("  %s %s\n", ref.IssueKey, ref.Title)
	}
}

func handleIssueDepAdd(args []string, jsonOut bool) {
	handleIssueDepEdge("add", args, jsonOut)
}

func handleIssueDepRemove(args []string, jsonOut bool) {
	handleIssueDepEdge("remove", args, jsonOut)
}

func handleIssueDepEdge(cmd string, args []string, jsonOut bool) {
	issueID, blockedBy, err := parseIssueDepEdgeArgs(cmd, args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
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

	var blocked, blocker proto.IssueGetResult
	if err := c.Call(ctx, proto.MethodIssueGet, proto.IssueGetParams{IssueID: issueID}, &blocked); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatCLIError(err))
		os.Exit(1)
	}
	if err := c.Call(ctx, proto.MethodIssueGet, proto.IssueGetParams{IssueID: blockedBy}, &blocker); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatCLIError(err))
		os.Exit(1)
	}
	if blocked.Issue == nil || blocker.Issue == nil {
		fmt.Fprintln(os.Stderr, "error: issue not found")
		os.Exit(1)
	}
	if blocked.Issue.ID == blocker.Issue.ID {
		fmt.Fprintln(os.Stderr, "error: an issue cannot be blocked by itself")
		os.Exit(1)
	}

	// ISSUE --blocked-by OTHER means OTHER blocks ISSUE.
	params := proto.DependencyAddParams{
		BlockingIssueID: blocker.Issue.ID,
		BlockedIssueID:  blocked.Issue.ID,
	}
	method := proto.MethodDependencyAdd
	if cmd == "remove" {
		method = proto.MethodDependencyRemove
	}
	if err := c.Call(ctx, method, params, nil); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", formatCLIError(err))
		os.Exit(1)
	}

	out := issueDepEdgeJSON{
		IssueID:          blocked.Issue.ID,
		IssueKey:         blocked.Issue.IssueKey,
		BlockedByID:      blocker.Issue.ID,
		BlockedByKey:     blocker.Issue.IssueKey,
		BlockingIssueID:  blocker.Issue.ID,
		BlockingIssueKey: blocker.Issue.IssueKey,
		BlockedIssueID:   blocked.Issue.ID,
		BlockedIssueKey:  blocked.Issue.IssueKey,
	}
	if jsonOut {
		printJSON(out)
		return
	}
	if cmd == "remove" {
		fmt.Printf("%s is no longer blocked by %s\n", out.IssueKey, out.BlockedByKey)
		return
	}
	fmt.Printf("%s is blocked by %s\n", out.IssueKey, out.BlockedByKey)
}
