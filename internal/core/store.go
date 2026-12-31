package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/toman92/beart/internal/proto"
)

var errUnknownCommentCursor = fmt.Errorf("unknown comment cursor")

type Querier interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
	Query(query string, args ...interface{}) (*sql.Rows, error)
	QueryRow(query string, args ...interface{}) *sql.Row
}

type Store struct{}

func NewStore() *Store {
	return &Store{}
}

func (s *Store) CreateProject(q Querier, p *proto.Project) error {
	_, err := q.Exec(
		`INSERT INTO projects (id, name, identifier, description, auto_complete_parent, auto_reopen_parent, version, deleted_at, deleted_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?, ?)`,
		p.ID, p.Name, p.Identifier, p.Description, p.AutoCompleteParent, btoi(p.AutoReopenParent),
		1, p.CreatedAt, p.UpdatedAt,
	)
	return err
}

func (s *Store) UpdateProject(q Querier, id string, updates map[string]interface{}, expectedVersion int) (int, error) {
	if expectedVersion > 0 {
		var cur int
		err := q.QueryRow("SELECT version FROM projects WHERE id = ? AND deleted_at IS NULL", id).Scan(&cur)
		if err != nil {
			return 0, err
		}
		if cur != expectedVersion {
			return cur, proto.ErrConflict(cur)
		}
	}
	set := ""
	args := []interface{}{}
	for k, v := range updates {
		if set != "" {
			set += ", "
		}
		set += k + " = ?"
		args = append(args, v)
	}
	set += ", version = version + 1, updated_at = ?"
	args = append(args, NowMS(), id)

	_, err := q.Exec("UPDATE projects SET "+set+" WHERE id = ? AND deleted_at IS NULL", args...)
	if err != nil {
		return 0, err
	}
	var newVersion int
	err = q.QueryRow("SELECT version FROM projects WHERE id = ?", id).Scan(&newVersion)
	return newVersion, err
}

func (s *Store) GetProject(q Querier, idOrIdentifier string) (*proto.Project, error) {
	var p proto.Project
	var deletedAt, deletedBy sql.NullString
	err := q.QueryRow(
		`SELECT id, name, identifier, description, auto_complete_parent, auto_reopen_parent, version, deleted_at, deleted_by, created_at, updated_at
		 FROM projects WHERE id = ? OR identifier = ?`, idOrIdentifier, idOrIdentifier,
	).Scan(&p.ID, &p.Name, &p.Identifier, &p.Description, &p.AutoCompleteParent, &p.AutoReopenParent,
		&p.Version, &deletedAt, &deletedBy, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if deletedAt.Valid {
		p.DeletedAt = &deletedAt.String
	}
	if deletedBy.Valid {
		p.DeletedBy = &deletedBy.String
	}
	return &p, nil
}

func (s *Store) SoftDeleteProject(q Querier, id, actorID string) error {
	now := NowMS()
	_, err := q.Exec("UPDATE projects SET deleted_at = ?, deleted_by = ?, version = version + 1, updated_at = ? WHERE id = ? AND deleted_at IS NULL",
		now, actorID, now, id)
	return err
}

func (s *Store) RestoreProject(q Querier, id string) error {
	now := NowMS()
	_, err := q.Exec("UPDATE projects SET deleted_at = NULL, deleted_by = NULL, version = version + 1, updated_at = ? WHERE id = ?", now, id)
	return err
}

func (s *Store) ListProjects(q Querier, limit int) ([]*proto.Project, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := q.Query(
		`SELECT id, name, identifier, description, auto_complete_parent, auto_reopen_parent, version, deleted_at, deleted_by, created_at, updated_at
		 FROM projects WHERE deleted_at IS NULL ORDER BY name LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []*proto.Project
	for rows.Next() {
		var p proto.Project
		var deletedAt, deletedBy sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &p.Identifier, &p.Description, &p.AutoCompleteParent, &p.AutoReopenParent,
			&p.Version, &deletedAt, &deletedBy, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if deletedAt.Valid {
			p.DeletedAt = &deletedAt.String
		}
		if deletedBy.Valid {
			p.DeletedBy = &deletedBy.String
		}
		projects = append(projects, &p)
	}
	return projects, rows.Err()
}

func (s *Store) AssignSequence(q Querier, projectID string) (int, string, error) {
	var maxSeq int
	err := q.QueryRow("SELECT COALESCE(MAX(sequence_number), 0) FROM issues WHERE project_id = ?", projectID).Scan(&maxSeq)
	if err != nil {
		return 0, "", err
	}
	seq := maxSeq + 1
	var identifier string
	err = q.QueryRow("SELECT identifier FROM projects WHERE id = ?", projectID).Scan(&identifier)
	if err != nil {
		return 0, "", err
	}
	issueKey := fmt.Sprintf("%s-%d", identifier, seq)
	return seq, issueKey, nil
}

func (s *Store) CreateIssue(q Querier, issue *proto.Issue) error {
	_, err := q.Exec(
		`INSERT INTO issues (id, project_id, iteration_id, parent_id, sequence_number, issue_key, title, description, state, priority, assignee_id, due_date, version, deleted_at, deleted_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, NULL, NULL, ?, ?)`,
		issue.ID, issue.ProjectID, issue.IterationID, issue.ParentID,
		issue.SequenceNumber, issue.IssueKey, issue.Title, issue.Description,
		issue.State, issue.Priority, issue.AssigneeID, issue.DueDate,
		issue.CreatedAt, issue.UpdatedAt,
	)
	return err
}

func (s *Store) GetIssue(q Querier, idOrKey string) (*proto.Issue, error) {
	var i proto.Issue
	var iterationID, parentID, assigneeID, dueDate, deletedAt, deletedBy, assigneeName sql.NullString
	err := q.QueryRow(
		`SELECT i.id, i.project_id, i.iteration_id, i.parent_id, i.sequence_number, i.issue_key, i.title, i.description, i.state, i.priority, i.assignee_id, i.due_date, i.version, i.deleted_at, i.deleted_by, i.created_at, i.updated_at, a.name
		 FROM issues i LEFT JOIN actors a ON a.id = i.assignee_id WHERE i.id = ? OR i.issue_key = ?`, idOrKey, idOrKey,
	).Scan(&i.ID, &i.ProjectID, &iterationID, &parentID, &i.SequenceNumber, &i.IssueKey,
		&i.Title, &i.Description, &i.State, &i.Priority, &assigneeID, &dueDate,
		&i.Version, &deletedAt, &deletedBy, &i.CreatedAt, &i.UpdatedAt, &assigneeName)
	if err != nil {
		return nil, err
	}
	if iterationID.Valid {
		i.IterationID = &iterationID.String
	}
	if parentID.Valid {
		i.ParentID = &parentID.String
	}
	if assigneeID.Valid {
		i.AssigneeID = &assigneeID.String
	}
	i.AssigneeName = assigneeName.String
	if dueDate.Valid {
		i.DueDate = &dueDate.String
	}
	if deletedAt.Valid {
		i.DeletedAt = &deletedAt.String
	}
	if deletedBy.Valid {
		i.DeletedBy = &deletedBy.String
	}
	return &i, nil
}

func (s *Store) UpdateIssueState(q Querier, id, state string, expectedVersion int) (int, error) {
	if expectedVersion > 0 {
		var cur int
		err := q.QueryRow("SELECT version FROM issues WHERE id = ? AND deleted_at IS NULL", id).Scan(&cur)
		if err != nil {
			return 0, err
		}
		if cur != expectedVersion {
			return cur, proto.ErrConflict(cur)
		}
	}
	now := NowMS()
	_, err := q.Exec("UPDATE issues SET state = ?, version = version + 1, updated_at = ? WHERE id = ? AND deleted_at IS NULL",
		state, now, id)
	if err != nil {
		return 0, err
	}
	var newVersion int
	err = q.QueryRow("SELECT version FROM issues WHERE id = ?", id).Scan(&newVersion)
	return newVersion, err
}

func (s *Store) UpdateIssue(q Querier, id string, updates map[string]interface{}, expectedVersion int) (int, error) {
	if expectedVersion > 0 {
		var cur int
		err := q.QueryRow("SELECT version FROM issues WHERE id = ? AND deleted_at IS NULL", id).Scan(&cur)
		if err != nil {
			return 0, err
		}
		if cur != expectedVersion {
			return cur, proto.ErrConflict(cur)
		}
	}
	if len(updates) == 0 {
		// Nothing to change: no-op, no version bump. An empty map would build
		// "SET , version = ..." (BRT-128).
		var cur int
		if err := q.QueryRow("SELECT version FROM issues WHERE id = ?", id).Scan(&cur); err != nil {
			return 0, err
		}
		return cur, nil
	}
	set := ""
	args := []interface{}{}
	for k, v := range updates {
		if set != "" {
			set += ", "
		}
		set += k + " = ?"
		args = append(args, v)
	}
	set += ", version = version + 1, updated_at = ?"
	now := NowMS()
	args = append(args, now, id)

	_, err := q.Exec("UPDATE issues SET "+set+" WHERE id = ? AND deleted_at IS NULL", args...)
	if err != nil {
		return 0, err
	}
	var newVersion int
	err = q.QueryRow("SELECT version FROM issues WHERE id = ?", id).Scan(&newVersion)
	return newVersion, err
}

func (s *Store) SoftDeleteIssue(q Querier, id, actorID string) error {
	now := NowMS()
	_, err := q.Exec("UPDATE issues SET deleted_at = ?, deleted_by = ?, version = version + 1, updated_at = ? WHERE id = ? AND deleted_at IS NULL",
		now, actorID, now, id)
	return err
}

func (s *Store) RestoreIssue(q Querier, id string) error {
	now := NowMS()
	_, err := q.Exec("UPDATE issues SET deleted_at = NULL, deleted_by = NULL, version = version + 1, updated_at = ? WHERE id = ?", now, id)
	return err
}

func (s *Store) ReparentIssue(q Querier, id string, parentID *string, expectedVersion int) (string, error) {
	if expectedVersion > 0 {
		var cur int
		err := q.QueryRow("SELECT version FROM issues WHERE id = ? AND deleted_at IS NULL", id).Scan(&cur)
		if err != nil {
			return "", err
		}
		if cur != expectedVersion {
			return "", proto.ErrConflict(cur)
		}
	}
	now := NowMS()
	if parentID != nil {
		_, err := q.Exec("UPDATE issues SET parent_id = ?, version = version + 1, updated_at = ? WHERE id = ? AND deleted_at IS NULL",
			*parentID, now, id)
		return now, err
	}
	_, err := q.Exec("UPDATE issues SET parent_id = NULL, version = version + 1, updated_at = ? WHERE id = ? AND deleted_at IS NULL",
		now, id)
	return now, err
}

func (s *Store) ReparentChildren(q Querier, oldParentID string, newParentID *string) (int64, error) {
	var res sql.Result
	var err error
	if newParentID != nil {
		res, err = q.Exec("UPDATE issues SET parent_id = ?, updated_at = ? WHERE parent_id = ? AND deleted_at IS NULL",
			*newParentID, NowMS(), oldParentID)
	} else {
		res, err = q.Exec("UPDATE issues SET parent_id = NULL, updated_at = ? WHERE parent_id = ? AND deleted_at IS NULL",
			NowMS(), oldParentID)
	}
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ListIssues(q Querier, limit int, cursor, sort, order string, filter proto.Filter) ([]*proto.Issue, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	allowedSorts := map[string]bool{
		"updated_at": true, "created_at": true, "title": true,
		"state": true, "state_importance": true, "priority": true, "sequence_number": true, "due_date": true,
	}
	if sort == "" {
		sort = "updated_at"
	} else if !allowedSorts[sort] {
		sort = "updated_at"
	}
	order = strings.ToUpper(order)
	allowedOrders := map[string]bool{"ASC": true, "DESC": true}
	if order == "" {
		if sort == "state_importance" {
			order = "ASC"
		} else {
			order = "DESC"
		}
	} else if !allowedOrders[order] {
		if sort == "state_importance" {
			order = "ASC"
		} else {
			order = "DESC"
		}
	}
	var whereClauses []string
	var args []interface{}

	if !filter.Deleted {
		whereClauses = append(whereClauses, "i.deleted_at IS NULL")
	}
	if filter.ProjectID != "" {
		whereClauses = append(whereClauses, "i.project_id = ?")
		args = append(args, filter.ProjectID)
	}
	if filter.State != "" {
		whereClauses = append(whereClauses, "i.state = ?")
		args = append(args, filter.State)
	}
	if filter.AssigneeID != "" {
		whereClauses = append(whereClauses, "i.assignee_id = ?")
		args = append(args, filter.AssigneeID)
	}
	if filter.Priority != "" {
		whereClauses = append(whereClauses, "i.priority = ?")
		args = append(args, filter.Priority)
	}
	if filter.IterationID != "" {
		whereClauses = append(whereClauses, "i.iteration_id = ?")
		args = append(args, filter.IterationID)
	}
	if filter.ParentID != "" {
		whereClauses = append(whereClauses, "i.parent_id = ?")
		args = append(args, filter.ParentID)
	}
	if filter.DueBefore != "" {
		whereClauses = append(whereClauses, "i.due_date < ?")
		args = append(args, filter.DueBefore)
	}
	if filter.DueAfter != "" {
		whereClauses = append(whereClauses, "i.due_date > ?")
		args = append(args, filter.DueAfter)
	}
	if filter.HasParent != nil {
		if *filter.HasParent {
			whereClauses = append(whereClauses, "i.parent_id IS NOT NULL")
		} else {
			whereClauses = append(whereClauses, "i.parent_id IS NULL")
		}
	}
	if filter.HasChildren != nil {
		if *filter.HasChildren {
			whereClauses = append(whereClauses, "i.id IN (SELECT parent_id FROM issues WHERE parent_id IS NOT NULL AND deleted_at IS NULL)")
		} else {
			whereClauses = append(whereClauses, "i.id NOT IN (SELECT parent_id FROM issues WHERE parent_id IS NOT NULL AND deleted_at IS NULL)")
		}
	}
	if filter.LabelID != "" {
		whereClauses = append(whereClauses, "i.id IN (SELECT issue_id FROM issue_labels WHERE label_id = ?)")
		args = append(args, filter.LabelID)
	}
	if filter.LabelKey != "" {
		whereClauses = append(whereClauses, `i.id IN (
			SELECT il.issue_id FROM issue_labels il
			JOIN labels l ON l.id = il.label_id
			WHERE l.name_key = ?)`)
		args = append(args, labelNameKey(filter.LabelKey))
	}
	if filter.BlockedBy != nil && *filter.BlockedBy {
		whereClauses = append(whereClauses, "i.id IN (SELECT blocked_issue_id FROM issue_dependencies)")
	}
	if filter.Blocking != nil && *filter.Blocking {
		whereClauses = append(whereClauses, "i.id IN (SELECT blocking_issue_id FROM issue_dependencies)")
	}

	where := ""
	if len(whereClauses) > 0 {
		where = " WHERE " + whereClauses[0]
		for _, c := range whereClauses[1:] {
			where += " AND " + c
		}
	}

	if cursor != "" {
		cursorClause, cursorArgs := issueListCursorWhere(sort, order, cursor)
		where += cursorClause
		args = append(args, cursorArgs...)
	}

	query := fmt.Sprintf(`SELECT i.id, i.project_id, i.iteration_id, i.parent_id, i.sequence_number, i.issue_key, i.title, i.description, i.state, i.priority, i.assignee_id, i.due_date, i.version, i.deleted_at, i.deleted_by, i.created_at, i.updated_at, a.name
		FROM issues i LEFT JOIN actors a ON a.id = i.assignee_id%s ORDER BY %s LIMIT ?`, where, issueListOrderBy(sort, order))
	args = append(args, limit+1)

	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var issues []*proto.Issue
	for rows.Next() {
		var i proto.Issue
		var iterationID, parentID, assigneeID, dueDate, deletedAt, deletedBy, assigneeName sql.NullString
		if err := rows.Scan(&i.ID, &i.ProjectID, &iterationID, &parentID, &i.SequenceNumber, &i.IssueKey,
			&i.Title, &i.Description, &i.State, &i.Priority, &assigneeID, &dueDate,
			&i.Version, &deletedAt, &deletedBy, &i.CreatedAt, &i.UpdatedAt, &assigneeName); err != nil {
			return nil, err
		}
		if iterationID.Valid {
			i.IterationID = &iterationID.String
		}
		if parentID.Valid {
			i.ParentID = &parentID.String
		}
		if assigneeID.Valid {
			i.AssigneeID = &assigneeID.String
		}
		i.AssigneeName = assigneeName.String
		if dueDate.Valid {
			i.DueDate = &dueDate.String
		}
		if deletedAt.Valid {
			i.DeletedAt = &deletedAt.String
		}
		if deletedBy.Valid {
			i.DeletedBy = &deletedBy.String
		}
		issues = append(issues, &i)
	}
	return issues, rows.Err()
}

func (s *Store) GetIssueChildren(q Querier, parentID string) ([]*proto.Issue, error) {
	rows, err := q.Query(
		`SELECT i.id, i.project_id, i.iteration_id, i.parent_id, i.sequence_number, i.issue_key, i.title, i.description, i.state, i.priority, i.assignee_id, i.due_date, i.version, i.deleted_at, i.deleted_by, i.created_at, i.updated_at, a.name
		 FROM issues i LEFT JOIN actors a ON a.id = i.assignee_id
		 WHERE i.parent_id = ? AND i.deleted_at IS NULL ORDER BY i.sequence_number`, parentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIssues(rows)
}

// GetIssueBlocking returns issues that issueID blocks (rows where issueID is the blocker).
func (s *Store) GetIssueBlocking(q Querier, issueID string) ([]*proto.Issue, error) {
	rows, err := q.Query(
		`SELECT i.id, i.project_id, i.iteration_id, i.parent_id, i.sequence_number, i.issue_key, i.title, i.description, i.state, i.priority, i.assignee_id, i.due_date, i.version, i.deleted_at, i.deleted_by, i.created_at, i.updated_at, a.name
		 FROM issue_dependencies d JOIN issues i ON i.id = d.blocked_issue_id
		 LEFT JOIN actors a ON a.id = i.assignee_id
		 WHERE d.blocking_issue_id = ? AND i.deleted_at IS NULL
		 ORDER BY i.issue_key`, issueID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIssues(rows)
}

// GetIssueBlockedBy returns issues that block issueID (rows where issueID is blocked).
func (s *Store) GetIssueBlockedBy(q Querier, issueID string) ([]*proto.Issue, error) {
	rows, err := q.Query(
		`SELECT i.id, i.project_id, i.iteration_id, i.parent_id, i.sequence_number, i.issue_key, i.title, i.description, i.state, i.priority, i.assignee_id, i.due_date, i.version, i.deleted_at, i.deleted_by, i.created_at, i.updated_at, a.name
		 FROM issue_dependencies d JOIN issues i ON i.id = d.blocking_issue_id
		 LEFT JOIN actors a ON a.id = i.assignee_id
		 WHERE d.blocked_issue_id = ? AND i.deleted_at IS NULL
		 ORDER BY i.issue_key`, issueID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanIssues(rows)
}

func (s *Store) GetIssueLabels(q Querier, issueID string) ([]*proto.Label, error) {
	rows, err := q.Query(
		`SELECT l.id, l.project_id, l.name, l.color, l.version, l.created_at, l.updated_at
		 FROM issue_labels il JOIN labels l ON l.id = il.label_id WHERE il.issue_id = ?`, issueID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var labels []*proto.Label
	for rows.Next() {
		var l proto.Label
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color, &l.Version, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		labels = append(labels, &l)
	}
	return labels, rows.Err()
}

func (s *Store) CreateIteration(q Querier, it *proto.Iteration) error {
	_, err := q.Exec(
		`INSERT INTO iterations (id, project_id, name, start_date, end_date, version, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, 1, ?, ?)`,
		it.ID, it.ProjectID, it.Name, it.StartDate, it.EndDate, it.CreatedAt, it.UpdatedAt,
	)
	return err
}

func (s *Store) GetIteration(q Querier, id string) (*proto.Iteration, error) {
	var it proto.Iteration
	err := q.QueryRow(
		`SELECT id, project_id, name, start_date, end_date, version, created_at, updated_at
		 FROM iterations WHERE id = ?`, id,
	).Scan(&it.ID, &it.ProjectID, &it.Name, &it.StartDate, &it.EndDate, &it.Version, &it.CreatedAt, &it.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *Store) UpdateIteration(q Querier, id string, updates map[string]interface{}, expectedVersion int) (int, error) {
	if expectedVersion > 0 {
		var cur int
		err := q.QueryRow("SELECT version FROM iterations WHERE id = ?", id).Scan(&cur)
		if err != nil {
			return 0, err
		}
		if cur != expectedVersion {
			return cur, proto.ErrConflict(cur)
		}
	}
	set := ""
	args := []interface{}{}
	for k, v := range updates {
		if set != "" {
			set += ", "
		}
		set += k + " = ?"
		args = append(args, v)
	}
	set += ", version = version + 1, updated_at = ?"
	args = append(args, NowMS(), id)

	_, err := q.Exec("UPDATE iterations SET "+set+" WHERE id = ?", args...)
	if err != nil {
		return 0, err
	}
	var newVersion int
	err = q.QueryRow("SELECT version FROM iterations WHERE id = ?", id).Scan(&newVersion)
	return newVersion, err
}

func (s *Store) DeleteIteration(q Querier, id string) error {
	_, err := q.Exec("DELETE FROM iterations WHERE id = ?", id)
	return err
}

func (s *Store) UnlinkIterationIssues(q Querier, iterationID string) error {
	_, err := q.Exec("UPDATE issues SET iteration_id = NULL WHERE iteration_id = ?", iterationID)
	return err
}

func (s *Store) ListIterations(q Querier, projectID string, limit int) ([]*proto.Iteration, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if projectID != "" {
		rows, err = q.Query(
			`SELECT id, project_id, name, start_date, end_date, version, created_at, updated_at
			 FROM iterations WHERE project_id = ? ORDER BY start_date DESC LIMIT ?`, projectID, limit,
		)
	} else {
		rows, err = q.Query(
			`SELECT id, project_id, name, start_date, end_date, version, created_at, updated_at
			 FROM iterations ORDER BY start_date DESC LIMIT ?`, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var its []*proto.Iteration
	for rows.Next() {
		var it proto.Iteration
		if err := rows.Scan(&it.ID, &it.ProjectID, &it.Name, &it.StartDate, &it.EndDate, &it.Version, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		its = append(its, &it)
	}
	return its, rows.Err()
}

func (s *Store) CreateLabel(q Querier, l *proto.Label) error {
	key := labelNameKey(l.Name)
	_, err := q.Exec(
		`INSERT INTO labels (id, project_id, name, name_key, color, version, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, 1, ?, ?)`,
		l.ID, l.ProjectID, l.Name, key, l.Color, l.CreatedAt, l.UpdatedAt,
	)
	return err
}

func (s *Store) GetLabel(q Querier, id string) (*proto.Label, error) {
	var l proto.Label
	err := q.QueryRow(
		`SELECT id, project_id, name, color, version, created_at, updated_at
		 FROM labels WHERE id = ?`, id,
	).Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color, &l.Version, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) GetLabelByProjectAndName(q Querier, projectID, name string) (*proto.Label, error) {
	var l proto.Label
	err := q.QueryRow(
		`SELECT id, project_id, name, color, version, created_at, updated_at
		 FROM labels WHERE project_id = ? AND name_key = ?`, projectID, labelNameKey(name),
	).Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color, &l.Version, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) UpdateLabel(q Querier, id string, updates map[string]interface{}, expectedVersion int) (int, error) {
	if expectedVersion > 0 {
		var cur int
		err := q.QueryRow("SELECT version FROM labels WHERE id = ?", id).Scan(&cur)
		if err != nil {
			return 0, err
		}
		if cur != expectedVersion {
			return cur, proto.ErrConflict(cur)
		}
	}
	set := ""
	args := []interface{}{}
	for k, v := range updates {
		if set != "" {
			set += ", "
		}
		set += k + " = ?"
		args = append(args, v)
	}
	set += ", version = version + 1, updated_at = ?"
	args = append(args, NowMS(), id)

	_, err := q.Exec("UPDATE labels SET "+set+" WHERE id = ?", args...)
	if err != nil {
		return 0, err
	}
	var newVersion int
	err = q.QueryRow("SELECT version FROM labels WHERE id = ?", id).Scan(&newVersion)
	return newVersion, err
}

func (s *Store) DeleteLabel(q Querier, id string) error {
	_, err := q.Exec("DELETE FROM labels WHERE id = ?", id)
	return err
}

func (s *Store) ListLabels(q Querier, projectID string, limit int) ([]*proto.Label, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if projectID != "" {
		rows, err = q.Query(
			`SELECT id, project_id, name, color, version, created_at, updated_at
			 FROM labels WHERE project_id = ? ORDER BY name_key LIMIT ?`, projectID, limit,
		)
	} else {
		rows, err = q.Query(
			`SELECT l.id, l.project_id, l.name, l.color, l.version, l.created_at, l.updated_at
			 FROM labels l
			 INNER JOIN (
			   SELECT name_key, MIN(id) AS keep_id FROM labels GROUP BY name_key
			 ) d ON l.id = d.keep_id
			 ORDER BY l.name_key LIMIT ?`, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var labels []*proto.Label
	for rows.Next() {
		var l proto.Label
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color, &l.Version, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		labels = append(labels, &l)
	}
	return labels, rows.Err()
}

func (s *Store) AssignLabel(q Querier, issueID, labelID string) error {
	_, err := q.Exec("INSERT OR IGNORE INTO issue_labels (issue_id, label_id) VALUES (?, ?)", issueID, labelID)
	return err
}

func (s *Store) UnassignLabel(q Querier, issueID, labelID string) error {
	_, err := q.Exec("DELETE FROM issue_labels WHERE issue_id = ? AND label_id = ?", issueID, labelID)
	return err
}

func (s *Store) ReplaceIssueLabels(q Querier, issueID string, labelIDs []string) error {
	_, err := q.Exec("DELETE FROM issue_labels WHERE issue_id = ?", issueID)
	if err != nil {
		return err
	}
	for _, lid := range labelIDs {
		if _, err := q.Exec("INSERT INTO issue_labels (issue_id, label_id) VALUES (?, ?)", issueID, lid); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AddDependency(q Querier, blockingID, blockedID string) error {
	_, err := q.Exec("INSERT INTO issue_dependencies (blocking_issue_id, blocked_issue_id, created_at) VALUES (?, ?, ?)",
		blockingID, blockedID, NowMS())
	return err
}

func (s *Store) DependencyExists(q Querier, blockingID, blockedID string) (bool, error) {
	var n int
	err := q.QueryRow(
		"SELECT COUNT(*) FROM issue_dependencies WHERE blocking_issue_id = ? AND blocked_issue_id = ?",
		blockingID, blockedID,
	).Scan(&n)
	return n > 0, err
}

func (s *Store) RemoveDependency(q Querier, blockingID, blockedID string) error {
	_, err := q.Exec("DELETE FROM issue_dependencies WHERE blocking_issue_id = ? AND blocked_issue_id = ?",
		blockingID, blockedID)
	return err
}

func (s *Store) GetBlockingIssueIDs(q Querier, issueID string) ([]string, []string, error) {
	rows, err := q.Query(
		`SELECT d.blocking_issue_id, i.issue_key
		 FROM issue_dependencies d JOIN issues i ON i.id = d.blocking_issue_id
		 WHERE d.blocked_issue_id = ? AND i.deleted_at IS NULL AND i.state <> 'done'`, issueID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ids []string
	var keys []string
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
		keys = append(keys, key)
	}
	return ids, keys, rows.Err()
}

func (s *Store) SiblingCount(q Querier, parentID string) (int, error) {
	var count int
	err := q.QueryRow("SELECT COUNT(*) FROM issues WHERE parent_id = ? AND deleted_at IS NULL AND state = 'done'", parentID).Scan(&count)
	return count, err
}

func (s *Store) TotalSiblingCount(q Querier, parentID string) (int, error) {
	var count int
	err := q.QueryRow("SELECT COUNT(*) FROM issues WHERE parent_id = ? AND deleted_at IS NULL", parentID).Scan(&count)
	return count, err
}

func (s *Store) GetNonDoneSiblingCount(q Querier, parentID string) (int, error) {
	var count int
	err := q.QueryRow("SELECT COUNT(*) FROM issues WHERE parent_id = ? AND deleted_at IS NULL AND state <> 'done'", parentID).Scan(&count)
	return count, err
}

func (s *Store) GetIssueParentID(q Querier, issueID string) (*string, error) {
	var parentID sql.NullString
	err := q.QueryRow("SELECT parent_id FROM issues WHERE id = ?", issueID).Scan(&parentID)
	if err != nil {
		return nil, err
	}
	if parentID.Valid {
		return &parentID.String, nil
	}
	return nil, nil
}

func (s *Store) GetIssueProjectID(q Querier, issueID string) (string, error) {
	var pid string
	err := q.QueryRow("SELECT project_id FROM issues WHERE id = ?", issueID).Scan(&pid)
	return pid, err
}

func (s *Store) GetIssueState(q Querier, issueID string) (string, error) {
	var state string
	err := q.QueryRow("SELECT state FROM issues WHERE id = ?", issueID).Scan(&state)
	return state, err
}

func (s *Store) GetActiveIssueIDsByProject(q Querier, projectID string) ([]string, error) {
	rows, err := q.Query("SELECT id FROM issues WHERE project_id = ? AND deleted_at IS NULL", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) CreateComment(q Querier, c *proto.IssueComment) error {
	_, err := q.Exec(
		`INSERT INTO issue_comments (id, issue_id, author_id, body, version, created_at, updated_at)
		 VALUES (?, ?, ?, ?, 1, ?, ?)`,
		c.ID, c.IssueID, c.AuthorID, c.Body, c.CreatedAt, c.UpdatedAt,
	)
	return err
}

func (s *Store) GetComment(q Querier, id string) (*proto.IssueComment, error) {
	var c proto.IssueComment
	var authorName sql.NullString
	err := q.QueryRow(
		`SELECT c.id, c.issue_id, c.author_id, a.name, c.body, c.version, c.created_at, c.updated_at
		 FROM issue_comments c LEFT JOIN actors a ON a.id = c.author_id WHERE c.id = ?`, id,
	).Scan(&c.ID, &c.IssueID, &c.AuthorID, &authorName, &c.Body, &c.Version, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	c.AuthorName = authorName.String
	return &c, nil
}

func (s *Store) UpdateComment(q Querier, id, body string, expectedVersion int) (int, error) {
	if expectedVersion > 0 {
		var cur int
		err := q.QueryRow("SELECT version FROM issue_comments WHERE id = ?", id).Scan(&cur)
		if err != nil {
			return 0, err
		}
		if cur != expectedVersion {
			return cur, proto.ErrConflict(cur)
		}
	}
	now := NowMS()
	_, err := q.Exec("UPDATE issue_comments SET body = ?, version = version + 1, updated_at = ? WHERE id = ?", body, now, id)
	if err != nil {
		return 0, err
	}
	var newVersion int
	err = q.QueryRow("SELECT version FROM issue_comments WHERE id = ?", id).Scan(&newVersion)
	return newVersion, err
}

func (s *Store) DeleteComment(q Querier, id string) error {
	_, err := q.Exec("DELETE FROM issue_comments WHERE id = ?", id)
	return err
}

func (s *Store) ListComments(q Querier, issueID string, limit int, cursor string) ([]*proto.IssueComment, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `SELECT c.id, c.issue_id, c.author_id, a.name, c.body, c.version, c.created_at, c.updated_at
		 FROM issue_comments c LEFT JOIN actors a ON a.id = c.author_id
		 WHERE c.issue_id = ?`
	args := []any{issueID}
	if cursor != "" {
		var createdAt, id string
		err := q.QueryRow(
			"SELECT created_at, id FROM issue_comments WHERE id = ? AND issue_id = ?",
			cursor, issueID,
		).Scan(&createdAt, &id)
		if err != nil {
			if err == sql.ErrNoRows {
				return nil, errUnknownCommentCursor
			}
			return nil, err
		}
		query += ` AND (c.created_at > ? OR (c.created_at = ? AND c.id > ?))`
		args = append(args, createdAt, createdAt, id)
	}
	query += ` ORDER BY c.created_at, c.id LIMIT ?`
	args = append(args, limit)
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var comments []*proto.IssueComment
	for rows.Next() {
		var c proto.IssueComment
		var authorName sql.NullString
		if err := rows.Scan(&c.ID, &c.IssueID, &c.AuthorID, &authorName, &c.Body, &c.Version, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.AuthorName = authorName.String
		comments = append(comments, &c)
	}
	return comments, rows.Err()
}

func (s *Store) GetActorByToken(q Querier, tokenHash string) (*proto.Actor, error) {
	var a proto.Actor
	var caps string
	err := q.QueryRow(
		"SELECT id, name, kind, capabilities, enabled FROM actors WHERE token_hash = ?", tokenHash,
	).Scan(&a.ID, &a.Name, &a.Kind, &caps, &a.Enabled)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(caps), &a.Capabilities)
	return &a, nil
}

func (s *Store) GetActor(q Querier, id string) (*proto.Actor, error) {
	var a proto.Actor
	var caps string
	err := q.QueryRow(
		"SELECT id, name, kind, capabilities, enabled FROM actors WHERE id = ?", id,
	).Scan(&a.ID, &a.Name, &a.Kind, &caps, &a.Enabled)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(caps), &a.Capabilities)
	return &a, nil
}

// FindActorsByName returns every actor whose name matches case-insensitively,
// without kind or capabilities. It compares in Go because SQLite only folds ASCII.
func (s *Store) FindActorsByName(q Querier, name string) ([]*proto.Actor, error) {
	rows, err := q.Query("SELECT id, name, enabled FROM actors")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var actors []*proto.Actor
	for rows.Next() {
		var a proto.Actor
		if err := rows.Scan(&a.ID, &a.Name, &a.Enabled); err != nil {
			return nil, err
		}
		if strings.EqualFold(a.Name, name) {
			actors = append(actors, &a)
		}
	}
	return actors, rows.Err()
}

func (s *Store) CreateActor(q Querier, a *proto.Actor, tokenHash string) error {
	capsJSON, _ := json.Marshal(a.Capabilities)
	now := NowMS()
	_, err := q.Exec(
		`INSERT INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Name, a.Kind, tokenHash, string(capsJSON), btoi(a.Enabled), now, now,
	)
	return err
}

func (s *Store) ListActors(q Querier, limit int) ([]*proto.Actor, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := q.Query("SELECT id, name, kind, capabilities, enabled FROM actors ORDER BY name LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var actors []*proto.Actor
	for rows.Next() {
		var a proto.Actor
		var caps string
		if err := rows.Scan(&a.ID, &a.Name, &a.Kind, &caps, &a.Enabled); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(caps), &a.Capabilities)
		actors = append(actors, &a)
	}
	return actors, rows.Err()
}

func (s *Store) RevokeActor(q Querier, id string) error {
	now := NowMS()
	_, err := q.Exec("UPDATE actors SET enabled = 0, updated_at = ? WHERE id = ?", now, id)
	return err
}

// RotateActorToken replaces the token hash, so the previous token stops matching.
func (s *Store) RotateActorToken(q Querier, id, tokenHash string) error {
	now := NowMS()
	_, err := q.Exec("UPDATE actors SET token_hash = ?, updated_at = ? WHERE id = ?", tokenHash, now, id)
	return err
}

func (s *Store) UpdateActor(q Querier, id string, updates map[string]interface{}) error {
	set := ""
	args := []interface{}{}
	for k, v := range updates {
		if set != "" {
			set += ", "
		}
		set += k + " = ?"
		args = append(args, v)
	}
	set += ", updated_at = ?"
	args = append(args, NowMS(), id)
	_, err := q.Exec("UPDATE actors SET "+set+" WHERE id = ?", args...)
	return err
}

func (s *Store) CacheIdempotency(q Querier, actorID, key, method string, response []byte) error {
	now := NowMS()
	id := NewUUIDv7()
	expires := timeAdd(now, 24*3600)
	_, err := q.Exec(
		"INSERT OR REPLACE INTO idempotency (id, actor_id, idempotency_key, method, response, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		id, actorID, key, method, response, now, expires,
	)
	return err
}

func (s *Store) GetIdempotency(q Querier, actorID, key string) ([]byte, error) {
	var resp []byte
	err := q.QueryRow(
		"SELECT response FROM idempotency WHERE actor_id = ? AND idempotency_key = ? AND expires_at > ?",
		actorID, key, NowMS(),
	).Scan(&resp)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return resp, err
}

func (s *Store) ListActivities(q Querier, issueID string, limit int, cursor string) ([]*proto.Activity, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	args := []interface{}{}
	where := ""
	if issueID != "" {
		where = " WHERE issue_id = ?"
		args = append(args, issueID)
	}
	if cursor != "" {
		if where == "" {
			where = " WHERE (created_at, id) < (SELECT created_at, id FROM activities WHERE id = ?)"
		} else {
			where += " AND (created_at, id) < (SELECT created_at, id FROM activities WHERE id = ?)"
		}
		args = append(args, cursor)
	}
	query := "SELECT id, issue_id, actor_id, scope, event_type, field_changed, old_value, new_value, created_at, prev_hash, current_hash FROM activities" + where + " ORDER BY created_at DESC, id DESC LIMIT ?"
	args = append(args, limit+1)
	rows, err = q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanActivities(rows)
}

func (s *Store) GetChainHead(q Querier) (*ChainHead, error) {
	var ch ChainHead
	err := q.QueryRow("SELECT install_id, last_hash, last_activity_id FROM chain_meta WHERE id = 1").Scan(
		&ch.InstallID, &ch.LastHash, &ch.LastActivityID,
	)
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

func scanIssues(rows *sql.Rows) ([]*proto.Issue, error) {
	var issues []*proto.Issue
	for rows.Next() {
		var i proto.Issue
		var iterationID, parentID, assigneeID, dueDate, deletedAt, deletedBy, assigneeName sql.NullString
		if err := rows.Scan(&i.ID, &i.ProjectID, &iterationID, &parentID, &i.SequenceNumber, &i.IssueKey,
			&i.Title, &i.Description, &i.State, &i.Priority, &assigneeID, &dueDate,
			&i.Version, &deletedAt, &deletedBy, &i.CreatedAt, &i.UpdatedAt, &assigneeName); err != nil {
			return nil, err
		}
		if iterationID.Valid {
			i.IterationID = &iterationID.String
		}
		if parentID.Valid {
			i.ParentID = &parentID.String
		}
		if assigneeID.Valid {
			i.AssigneeID = &assigneeID.String
		}
		i.AssigneeName = assigneeName.String
		if dueDate.Valid {
			i.DueDate = &dueDate.String
		}
		if deletedAt.Valid {
			i.DeletedAt = &deletedAt.String
		}
		if deletedBy.Valid {
			i.DeletedBy = &deletedBy.String
		}
		issues = append(issues, &i)
	}
	return issues, rows.Err()
}

func scanActivities(rows *sql.Rows) ([]*proto.Activity, error) {
	var activities []*proto.Activity
	for rows.Next() {
		var a proto.Activity
		var prevHash sql.NullString
		var issueID sql.NullString
		var fieldChanged sql.NullString
		var oldVal sql.NullString
		var newVal sql.NullString
		err := rows.Scan(&a.ID, &issueID, &a.ActorID, &a.Scope, &a.EventType, &fieldChanged,
			&oldVal, &newVal, &a.CreatedAt, &prevHash, &a.CurrentHash)
		if err != nil {
			return nil, err
		}
		if issueID.Valid {
			a.IssueID = &issueID.String
		}
		if fieldChanged.Valid {
			a.FieldChanged = fieldChanged.String
		}
		if oldVal.Valid {
			a.OldValue = &oldVal.String
		}
		if newVal.Valid {
			a.NewValue = &newVal.String
		}
		if prevHash.Valid && prevHash.String != "" {
			a.PrevHash = &prevHash.String
		}
		activities = append(activities, &a)
	}
	return activities, rows.Err()
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func timeAdd(t string, seconds int) string {
	parsed, err := time.Parse("2006-01-02T15:04:05.000Z", t)
	if err != nil {
		return NowMS()
	}
	return parsed.Add(time.Duration(seconds) * time.Second).UTC().Format("2006-01-02T15:04:05.000Z")
}
