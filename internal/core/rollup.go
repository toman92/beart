package core

import (
	"database/sql"

	"github.com/tomanator/beart/internal/proto"
)

type RollupConfig struct {
	MaxNestingDepth int
}

type RollupEngine struct {
	config RollupConfig
}

func NewRollupEngine(config RollupConfig) *RollupEngine {
	return &RollupEngine{config: config}
}

func (re *RollupEngine) UpwardRollup(tx *sql.Tx, childID, actorID string, store *Store, hmacKey []byte) error {
	depth := 0
	currentID := childID

	for depth < re.config.MaxNestingDepth {
		parentID, err := store.GetIssueParentID(tx, currentID)
		if err != nil {
			return err
		}
		if parentID == nil {
			return nil
		}

		parent, err := store.GetIssue(tx, *parentID)
		if err != nil {
			return err
		}
		if parent.DeletedAt != nil {
			return nil
		}

		nonDone, err := store.GetNonDoneSiblingCount(tx, *parentID)
		if err != nil {
			return err
		}

		if nonDone == 0 {
			project, err := store.GetProject(tx, parent.ProjectID)
			if err != nil {
				return err
			}
			target := project.AutoCompleteParent
			if target == "off" {
				return nil
			}

			fromState := parent.State
			newVersion, err := store.UpdateIssueState(tx, *parentID, target, 0)
			if err != nil {
				return err
			}

			now := NowMS()
			parentVersion := parent.Version
			_ = newVersion
			_ = parentVersion

			act := &proto.Activity{
				ID:           NewUUIDv7(),
				IssueID:      parentID,
				ActorID:      actorID,
				Scope:        "issue",
				EventType:    "update_state",
				FieldChanged: "state",
				OldValue:     &fromState,
				NewValue:     &target,
				CreatedAt:    now,
			}
			if _, err := AppendActivity(tx, hmacKey, act); err != nil {
				return err
			}
		}

		currentID = *parentID
		depth++
	}
	return nil
}

func (re *RollupEngine) DownwardReopen(tx *sql.Tx, childID, actorID string, store *Store, hmacKey []byte) error {
	depth := 0
	currentID := childID

	for depth < re.config.MaxNestingDepth {
		parentID, err := store.GetIssueParentID(tx, currentID)
		if err != nil {
			return err
		}
		if parentID == nil {
			return nil
		}

		parent, err := store.GetIssue(tx, *parentID)
		if err != nil {
			return err
		}
		if parent.DeletedAt != nil {
			return nil
		}

		project, err := store.GetProject(tx, parent.ProjectID)
		if err != nil {
			return err
		}
		if !project.AutoReopenParent {
			return nil
		}

		if parent.State == proto.StateDone || parent.State == proto.StateReview {
			fromState := parent.State
			_, err := store.UpdateIssueState(tx, *parentID, proto.StateInProgress, 0)
			if err != nil {
				return err
			}

			now := NowMS()
			act := &proto.Activity{
				ID:           NewUUIDv7(),
				IssueID:      parentID,
				ActorID:      actorID,
				Scope:        "issue",
				EventType:    "update_state",
				FieldChanged: "state",
				OldValue:     &fromState,
				NewValue:     strPtr(proto.StateInProgress),
				CreatedAt:    now,
			}
			if _, err := AppendActivity(tx, hmacKey, act); err != nil {
				return err
			}

			if fromState == proto.StateDone {
				return nil
			}
		} else {
			return nil
		}

		currentID = *parentID
		depth++
	}
	return nil
}

func (re *RollupEngine) DownwardStart(tx *sql.Tx, parentID, actorID string, store *Store, hmacKey []byte) error {
	return re.cascadeBacklogDescendants(tx, parentID, actorID, store, hmacKey, 0)
}

func (re *RollupEngine) cascadeBacklogDescendants(tx *sql.Tx, parentID, actorID string, store *Store, hmacKey []byte, depth int) error {
	if depth >= re.config.MaxNestingDepth {
		return nil
	}

	children, err := store.GetIssueChildren(tx, parentID)
	if err != nil {
		return err
	}

	for _, child := range children {
		if child.DeletedAt != nil {
			continue
		}
		if child.State == proto.StateBacklog {
			fromState := child.State
			now := NowMS()
			_, err := store.UpdateIssueState(tx, child.ID, proto.StateInProgress, 0)
			if err != nil {
				return err
			}
			act := &proto.Activity{
				ID:           NewUUIDv7(),
				IssueID:      &child.ID,
				ActorID:      actorID,
				Scope:        "issue",
				EventType:    "update_state",
				FieldChanged: "state",
				OldValue:     &fromState,
				NewValue:     strPtr(proto.StateInProgress),
				CreatedAt:    now,
			}
			if _, err := AppendActivity(tx, hmacKey, act); err != nil {
				return err
			}
		}
		if err := re.cascadeBacklogDescendants(tx, child.ID, actorID, store, hmacKey, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (re *RollupEngine) CheckNestingDepth(q Querier, parentID string) (int, error) {
	depth := 0
	currentID := parentID
	for depth < re.config.MaxNestingDepth {
		var pid sql.NullString
		err := q.QueryRow("SELECT parent_id FROM issues WHERE id = ?", currentID).Scan(&pid)
		if err != nil {
			return 0, err
		}
		if !pid.Valid {
			return depth, nil
		}
		currentID = pid.String
		depth++
	}
	if depth >= re.config.MaxNestingDepth {
		return depth, nil
	}
	return depth, nil
}

func strPtr(s string) *string {
	return &s
}
