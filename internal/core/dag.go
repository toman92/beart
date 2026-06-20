package core

import (
	"fmt"

	"github.com/tomanator/beart/internal/proto"
)

const DefaultDepthCap = 1000

func CheckCycle(db Querier, blockingID, blockedID string, depthCap int) (wouldCycle bool, depth int, err error) {
	query := `
	WITH RECURSIVE check_cycle(node, depth) AS (
		VALUES(?1, 0)
		UNION ALL
		SELECT dep.blocked_issue_id, cc.depth + 1
		FROM issue_dependencies dep
		JOIN check_cycle cc ON dep.blocking_issue_id = cc.node
		WHERE cc.depth + 1 <= ?2
	)
	SELECT
		EXISTS(SELECT 1 FROM check_cycle WHERE node = ?3) AS would_cycle,
		COALESCE((SELECT MAX(depth) FROM check_cycle), 0) AS max_depth
	`
	var wc bool
	var md int
	err = db.QueryRow(query, blockedID, depthCap, blockingID).Scan(&wc, &md)
	if err != nil {
		return false, 0, fmt.Errorf("cycle check: %w", err)
	}
	if wc {
		return true, md, nil
	}
	if md >= depthCap {
		return false, md, proto.ErrDependencyDepth(md, depthCap)
	}
	return false, md, nil
}
