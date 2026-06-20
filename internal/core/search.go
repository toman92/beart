package core

import (
	"database/sql"

	"github.com/tomanator/beart/internal/proto"
)

type SearchEngine struct{}

func NewSearchEngine() *SearchEngine {
	return &SearchEngine{}
}

type searchRow struct {
	IssueID       string
	ProjectID     string
	IterationID   sql.NullString
	ParentID      sql.NullString
	SequenceNumber int
	IssueKey      string
	Title         string
	Description   string
	State         string
	Priority      string
	AssigneeID    sql.NullString
	DueDate       sql.NullString
	Version       int
	DeletedAt     sql.NullString
	DeletedBy     sql.NullString
	CreatedAt     string
	UpdatedAt     string
	Snippet       string
	Rank          float64
}

func (se *SearchEngine) SearchIssues(db *sql.DB, query string, limit int) ([]*proto.SearchResult, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	sqlQuery := `
	SELECT i.id, i.project_id, i.iteration_id, i.parent_id, i.sequence_number, i.issue_key,
		i.title, i.description, i.state, i.priority, i.assignee_id, i.due_date,
		i.version, i.deleted_at, i.deleted_by, i.created_at, i.updated_at,
		snippet(issues_fts, 1, '<b>', '</b>', '...', 32) AS snippet,
		rank
	FROM issues_fts
	JOIN issues i ON i.rowid = issues_fts.rowid
	WHERE issues_fts MATCH ? AND i.deleted_at IS NULL
	ORDER BY rank
	LIMIT ?
	`

	rows, err := db.Query(sqlQuery, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*proto.SearchResult
	for rows.Next() {
		var sr searchRow
		err := rows.Scan(
			&sr.IssueID, &sr.ProjectID, &sr.IterationID, &sr.ParentID,
			&sr.SequenceNumber, &sr.IssueKey, &sr.Title, &sr.Description,
			&sr.State, &sr.Priority, &sr.AssigneeID, &sr.DueDate,
			&sr.Version, &sr.DeletedAt, &sr.DeletedBy, &sr.CreatedAt, &sr.UpdatedAt,
			&sr.Snippet, &sr.Rank,
		)
		if err != nil {
			return nil, err
		}

		issue := &proto.Issue{
			ID:             sr.IssueID,
			ProjectID:      sr.ProjectID,
			SequenceNumber: sr.SequenceNumber,
			IssueKey:       sr.IssueKey,
			Title:          sr.Title,
			Description:    sr.Description,
			State:          sr.State,
			Priority:       sr.Priority,
			Version:        sr.Version,
			CreatedAt:      sr.CreatedAt,
			UpdatedAt:      sr.UpdatedAt,
		}
		if sr.IterationID.Valid {
			issue.IterationID = &sr.IterationID.String
		}
		if sr.ParentID.Valid {
			issue.ParentID = &sr.ParentID.String
		}
		if sr.AssigneeID.Valid {
			issue.AssigneeID = &sr.AssigneeID.String
		}
		if sr.DueDate.Valid {
			issue.DueDate = &sr.DueDate.String
		}
		if sr.DeletedAt.Valid {
			issue.DeletedAt = &sr.DeletedAt.String
		}
		if sr.DeletedBy.Valid {
			issue.DeletedBy = &sr.DeletedBy.String
		}

		results = append(results, &proto.SearchResult{
			Issue:   issue,
			Snippet: sr.Snippet,
			Rank:    sr.Rank,
		})
	}
	return results, rows.Err()
}
