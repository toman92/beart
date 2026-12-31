package core

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/toman92/beart/internal/proto"
)

func createIssueFull(t *testing.T, h *CoreHandler, rc proto.RequestContext, p proto.IssueCreateParams) proto.Issue {
	t.Helper()
	raw, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIssueCreate,
		Params: mustJSON(p),
	})
	if rpcErr != nil {
		t.Fatalf("create issue: %v", rpcErr)
	}
	var issue proto.Issue
	if err := json.Unmarshal(raw, &issue); err != nil {
		t.Fatal(err)
	}
	return issue
}

func TestIssueListRPC_QuickFiltersAreServerSide(t *testing.T) {
	h, rc, projID := issueListHandler(t)

	today := time.Now().UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	yesterday := today.AddDate(0, 0, -1).Format("2006-01-02")
	inThreeDays := today.AddDate(0, 0, 3).Format("2006-01-02")
	inTenDays := today.AddDate(0, 0, 10).Format("2006-01-02")

	iterRaw, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodIterationCreate,
		Params: mustJSON(proto.IterationCreateParams{
			ProjectID: projID,
			Name:      "Sprint",
			StartDate: today.Format("2006-01-02"),
			EndDate:   today.AddDate(0, 0, 14).Format("2006-01-02"),
		}),
	})
	if rpcErr != nil {
		t.Fatalf("iteration.create: %v", rpcErr)
	}
	var iter proto.Iteration
	if err := json.Unmarshal(iterRaw, &iter); err != nil {
		t.Fatal(err)
	}

	// Unrelated issues so a client-side filter of the first page would miss the match
	// when listing by sequence_number ascending with limit 1.
	for i := 0; i < 3; i++ {
		createIssueFull(t, h, rc, proto.IssueCreateParams{
			ProjectID: projID,
			Title:     fmt.Sprintf("noise %d", i),
			Priority:  proto.PriorityLow,
		})
	}

	assignee := rc.Actor.ID
	match := createIssueFull(t, h, rc, proto.IssueCreateParams{
		ProjectID:   projID,
		Title:       "match",
		Priority:    proto.PriorityHigh,
		AssigneeID:  &assignee,
		IterationID: &iter.ID,
		DueDate:     &inThreeDays,
		LabelNames:  []string{"bug"},
		State:       proto.StateTodo,
	})
	overdue := createIssueFull(t, h, rc, proto.IssueCreateParams{
		ProjectID: projID,
		Title:     "overdue",
		DueDate:   &yesterday,
	})
	later := createIssueFull(t, h, rc, proto.IssueCreateParams{
		ProjectID: projID,
		Title:     "later",
		DueDate:   &inTenDays,
	})
	blocker := createIssueFull(t, h, rc, proto.IssueCreateParams{
		ProjectID: projID,
		Title:     "blocker",
	})
	blocked := createIssueFull(t, h, rc, proto.IssueCreateParams{
		ProjectID: projID,
		Title:     "blocked",
	})
	if _, rpcErr := h.Handle(context.Background(), rc, proto.Request{
		Method: proto.MethodDependencyAdd,
		Params: mustJSON(proto.DependencyAddParams{
			BlockingIssueID: blocker.ID,
			BlockedIssueID:  blocked.ID,
		}),
	}); rpcErr != nil {
		t.Fatalf("dependency.add: %v", rpcErr)
	}

	page := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{
			Limit: 1,
			Sort:  proto.IssueSortSequenceNumber,
			Order: "asc",
			Filter: proto.Filter{
				ProjectID:   projID,
				State:       proto.StateTodo,
				AssigneeID:  assignee,
				LabelKey:    "bug",
				Priority:    proto.PriorityHigh,
				IterationID: iter.ID,
			},
		},
	})
	if len(page.Items) != 1 || page.Items[0].ID != match.ID {
		t.Fatalf("combined filters = %+v, want %s", page.Items, match.ID)
	}

	dueAfter := today.AddDate(0, 0, -1).Format("2006-01-02")
	dueBefore := today.AddDate(0, 0, 8).Format("2006-01-02")
	soon := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{
			Limit:  50,
			Filter: proto.Filter{ProjectID: projID, DueAfter: dueAfter, DueBefore: dueBefore},
		},
	})
	if !issuePageContains(soon, match.ID) || issuePageContains(soon, overdue.ID) || issuePageContains(soon, later.ID) {
		t.Fatalf("due-soon page = %v", issuePageIDs(soon))
	}

	over := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{
			Limit:  50,
			Filter: proto.Filter{ProjectID: projID, DueBefore: today.Format("2006-01-02")},
		},
	})
	if !issuePageContains(over, overdue.ID) || issuePageContains(over, match.ID) {
		t.Fatalf("overdue page = %v", issuePageIDs(over))
	}

	blockedFlag := true
	blockedPage := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{
			Limit:  50,
			Filter: proto.Filter{ProjectID: projID, BlockedBy: &blockedFlag},
		},
	})
	if len(blockedPage.Items) != 1 || blockedPage.Items[0].ID != blocked.ID {
		t.Fatalf("blocked page = %v, want %s", issuePageIDs(blockedPage), blocked.ID)
	}

	mine := listIssuesRPC(t, h, rc, proto.IssueListParams{
		PageRequest: proto.PageRequest{
			Limit:  50,
			Filter: proto.Filter{ProjectID: projID, AssigneeID: assignee},
		},
	})
	if len(mine.Items) != 1 || mine.Items[0].ID != match.ID {
		t.Fatalf("mine page = %v, want %s", issuePageIDs(mine), match.ID)
	}
}

func issuePageContains(page proto.PageResponse[proto.Issue], id string) bool {
	for _, item := range page.Items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func issuePageIDs(page proto.PageResponse[proto.Issue]) []string {
	ids := make([]string, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.Title
	}
	return ids
}
