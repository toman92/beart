package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/toman92/beart/internal/client"
	"github.com/toman92/beart/internal/proto"
)

func main() {
	ctx := context.Background()
	c, err := client.NewClient("/run/user/1000/local-tracker/core.sock", "bt_S_VLbOgalhgdHHSGdaqSNlnsr39GWHqZRnawVFufDYA")
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}

	var projects proto.PageResponse[proto.Project]
	if err := c.Call(ctx, proto.MethodProjectList, nil, &projects); err != nil {
		log.Fatalf("Failed to list projects: %v", err)
	}

	var projectID string
	for _, p := range projects.Items {
		if p.Identifier == "BRT" {
			projectID = p.ID
			break
		}
	}
	if projectID == "" {
		log.Fatalf("BRT project not found")
	}

	fmt.Printf("Using Project: %s\n", projectID)

	labelNames := []string{"docs", "core", "ipc", "cli", "daemon", "mcp", "tui", "ci", "ops", "bug"}
	labelIDs := make(map[string]string)

	for _, name := range labelNames {
		var res proto.Label
		err := c.Call(ctx, proto.MethodLabelCreate, proto.LabelCreateParams{
			ProjectID: projectID,
			Name:      name,
			Color:     "#888888",
		}, &res)
		if err != nil {
			fmt.Printf("Label %s creation err: %v\n", name, err)
		} else {
			labelIDs[name] = res.ID
		}
	}

	var existingLabels proto.PageResponse[proto.Label]
	if err := c.Call(ctx, proto.MethodLabelList, nil, &existingLabels); err == nil {
		for _, l := range existingLabels.Items {
			labelIDs[l.Name] = l.ID
		}
	}

	iterations := []struct {
		Name  string
		Start string
		End   string
	}{
		{"Phase 0: Skeleton & Design", "2026-06-01", "2026-06-05"},
		{"Wave 1: Core & IPC", "2026-06-06", "2026-06-10"},
		{"Wave 2: Frontends", "2026-06-11", "2026-06-15"},
		{"Wave 3: CI, Testing & Polish", "2026-06-16", "2026-06-20"},
		{"Wave 4: Post-Launch Support", "2026-06-21", "2026-06-25"},
	}

	iterationIDs := make(map[string]string)
	for _, iter := range iterations {
		var res proto.Iteration
		err := c.Call(ctx, proto.MethodIterationCreate, proto.IterationCreateParams{
			ProjectID: projectID,
			Name:      iter.Name,
			StartDate: iter.Start,
			EndDate:   iter.End,
		}, &res)
		if err != nil {
			fmt.Printf("Iteration %s creation err: %v\n", iter.Name, err)
		} else {
			iterationIDs[iter.Name] = res.ID
		}
	}

	var existingIterations proto.PageResponse[proto.Iteration]
	if err := c.Call(ctx, proto.MethodIterationList, proto.IterationListParams{}, &existingIterations); err == nil {
		for _, i := range existingIterations.Items {
			iterationIDs[i.Name] = i.ID
		}
	}

	issues := []struct {
		Title     string
		Iteration string
		Labels    []string
	}{
		{"Draft Initial Design Specification", "Phase 0: Skeleton & Design", []string{"docs"}},
		{"Initialize Foundation Skeleton", "Phase 0: Skeleton & Design", []string{"core", "tui"}},
		{"Build Core Engine", "Wave 1: Core & IPC", []string{"core"}},
		{"Develop IPC Server", "Wave 1: Core & IPC", []string{"ipc"}},
		{"Develop Shared UDS Client", "Wave 1: Core & IPC", []string{"ipc"}},
		{"Build Daemon Service", "Wave 2: Frontends", []string{"daemon"}},
		{"Implement MCP Server", "Wave 2: Frontends", []string{"mcp"}},
		{"Build Terminal User Interface (TUI)", "Wave 2: Frontends", []string{"tui"}},
		{"Finalize CLI Interface", "Wave 2: Frontends", []string{"cli"}},
		{"Setup CI Pipeline", "Wave 3: CI, Testing & Polish", []string{"ci"}},
		{"Write Integration Tests", "Wave 3: CI, Testing & Polish", []string{"ci"}},
		{"Deployment Polish", "Wave 3: CI, Testing & Polish", []string{"ops"}},
		{"Write Usage Documentation", "Wave 3: CI, Testing & Polish", []string{"docs"}},
		{"Fix Systemd Daemon Startup", "Wave 4: Post-Launch Support", []string{"daemon", "bug"}},
		{"Fix TUI Token Parsing", "Wave 4: Post-Launch Support", []string{"tui", "bug"}},
		{"Resolve CLI & Daemon Bugs", "Wave 4: Post-Launch Support", []string{"cli", "core", "bug"}},
	}

	for _, issue := range issues {
		var labs []string
		for _, l := range issue.Labels {
			if id, ok := labelIDs[l]; ok {
				labs = append(labs, id)
			}
		}

		iterID := iterationIDs[issue.Iteration]

		var res proto.Issue
		err := c.Call(ctx, proto.MethodIssueCreate, proto.IssueCreateParams{
			ProjectID:   projectID,
			Title:       issue.Title,
			IterationID: &iterID,
			Labels:      labs,
		}, &res)

		if err != nil {
			fmt.Printf("Issue '%s' creation err: %v\n", issue.Title, err)
		} else {
			fmt.Printf("Created Issue: %s\n", res.IssueKey)

			time.Sleep(100 * time.Millisecond)

			_ = c.Call(ctx, proto.MethodIssueUpdateState, proto.IssueUpdateStateParams{
				IssueID: res.ID,
				State:   proto.StateTodo,
			}, &proto.Issue{})

			_ = c.Call(ctx, proto.MethodIssueUpdateState, proto.IssueUpdateStateParams{
				IssueID: res.ID,
				State:   proto.StateInProgress,
			}, &proto.Issue{})

			_ = c.Call(ctx, proto.MethodIssueUpdateState, proto.IssueUpdateStateParams{
				IssueID: res.ID,
				State:   proto.StateReview,
			}, &proto.Issue{})

			_ = c.Call(ctx, proto.MethodIssueUpdateState, proto.IssueUpdateStateParams{
				IssueID: res.ID,
				State:   proto.StateDone,
			}, &proto.Issue{})
		}
	}

	fmt.Println("Done")
}
