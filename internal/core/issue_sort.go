package core

import "fmt"

// Workflow order for flat issue lists: review → in_progress → todo → backlog → done.
const (
	issueStateRankExpr = `CASE i.state WHEN 'review' THEN 0 WHEN 'in_progress' THEN 1 WHEN 'todo' THEN 2 WHEN 'backlog' THEN 3 WHEN 'done' THEN 4 ELSE 5 END`
	issueStateRankBare = `CASE state WHEN 'review' THEN 0 WHEN 'in_progress' THEN 1 WHEN 'todo' THEN 2 WHEN 'backlog' THEN 3 WHEN 'done' THEN 4 ELSE 5 END`
)

func issueListOrderBy(sort, order string) string {
	if sort == "state_importance" {
		rankDir := "ASC"
		if order == "DESC" {
			rankDir = "DESC"
		}
		return fmt.Sprintf("%s %s, i.updated_at DESC, i.sequence_number DESC", issueStateRankExpr, rankDir)
	}
	return fmt.Sprintf("i.%s %s, i.sequence_number %s", sort, order, order)
}

// issueListCursorWhere returns a WHERE fragment for keyset pagination after cursorID.
// Secondary sort within state_importance is always updated_at DESC, sequence_number DESC.
func issueListCursorWhere(sort, order, cursorID string) (string, []interface{}) {
	if sort != "state_importance" {
		op := "<"
		if order == "ASC" {
			op = ">"
		}
		return fmt.Sprintf(" AND (i.%s, i.sequence_number) %s (SELECT %s, sequence_number FROM issues WHERE id = ?)", sort, op, sort), []interface{}{cursorID}
	}

	rankCmp := ">"
	if order == "DESC" {
		rankCmp = "<"
	}
	clause := fmt.Sprintf(` AND (
		(%s) %s (SELECT %s FROM issues WHERE id = ?)
		OR ((%s) = (SELECT %s FROM issues WHERE id = ?) AND i.updated_at < (SELECT updated_at FROM issues WHERE id = ?))
		OR ((%s) = (SELECT %s FROM issues WHERE id = ?) AND i.updated_at = (SELECT updated_at FROM issues WHERE id = ?) AND i.sequence_number < (SELECT sequence_number FROM issues WHERE id = ?))
	)`, issueStateRankExpr, rankCmp, issueStateRankBare,
		issueStateRankExpr, issueStateRankBare,
		issueStateRankExpr, issueStateRankBare)
	args := make([]interface{}, 6)
	for i := range args {
		args[i] = cursorID
	}
	return clause, args
}
