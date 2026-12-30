package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/toman92/beart/internal/proto"
)

type ChainHead struct {
	InstallID      string
	LastHash       string
	LastActivityID string
}

type canonicalActivity struct {
	ID           string  `json:"id"`
	IssueID      *string `json:"issue_id"`
	ActorID      string  `json:"actor_id"`
	Scope        string  `json:"scope"`
	EventType    string  `json:"event_type"`
	FieldChanged string  `json:"field_changed"`
	OldValue     *string `json:"old_value"`
	NewValue     *string `json:"new_value"`
	CreatedAt    string  `json:"created_at"`
}

func canonicalJSON(act *canonicalActivity) (string, error) {
	var b strings.Builder
	b.WriteString(`{"id":"`)
	b.WriteString(jsonEscape(act.ID))
	b.WriteString(`","issue_id":`)
	if act.IssueID == nil {
		b.WriteString(`null`)
	} else {
		b.WriteString(`"`)
		b.WriteString(jsonEscape(*act.IssueID))
		b.WriteString(`"`)
	}
	b.WriteString(`,"actor_id":"`)
	b.WriteString(jsonEscape(act.ActorID))
	b.WriteString(`","scope":"`)
	b.WriteString(jsonEscape(act.Scope))
	b.WriteString(`","event_type":"`)
	b.WriteString(jsonEscape(act.EventType))
	b.WriteString(`","field_changed":"`)
	b.WriteString(jsonEscape(act.FieldChanged))
	b.WriteString(`","old_value":`)
	if act.OldValue == nil {
		b.WriteString(`null`)
	} else {
		b.WriteString(`"`)
		b.WriteString(jsonEscape(*act.OldValue))
		b.WriteString(`"`)
	}
	b.WriteString(`,"new_value":`)
	if act.NewValue == nil {
		b.WriteString(`null`)
	} else {
		b.WriteString(`"`)
		b.WriteString(jsonEscape(*act.NewValue))
		b.WriteString(`"`)
	}
	b.WriteString(`,"created_at":"`)
	b.WriteString(jsonEscape(act.CreatedAt))
	b.WriteString(`"}`)
	return b.String(), nil
}

func jsonEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\t", "\\t")
	return s
}

func computeHMAC(key []byte, prevHash, canonical string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(prevHash))
	mac.Write([]byte(canonical))
	return hex.EncodeToString(mac.Sum(nil))
}

func hmacHexEqual(expected, actual string) bool {
	left, err1 := hex.DecodeString(expected)
	right, err2 := hex.DecodeString(actual)
	if err1 != nil || err2 != nil {
		return false
	}
	return hmac.Equal(left, right)
}

func getChainHead(tx *sql.Tx) (*ChainHead, error) {
	var ch ChainHead
	err := tx.QueryRow("SELECT install_id, last_hash, last_activity_id FROM chain_meta WHERE id = 1").Scan(
		&ch.InstallID, &ch.LastHash, &ch.LastActivityID,
	)
	if err != nil {
		return nil, fmt.Errorf("get chain head: %w", err)
	}
	return &ch, nil
}

func AppendActivity(tx *sql.Tx, hmacKey []byte, act *proto.Activity) (*proto.Activity, error) {
	ch, err := getChainHead(tx)
	if err != nil {
		return nil, err
	}
	canon, err := canonicalJSON(&canonicalActivity{
		ID:           act.ID,
		IssueID:      act.IssueID,
		ActorID:      act.ActorID,
		Scope:        act.Scope,
		EventType:    act.EventType,
		FieldChanged: act.FieldChanged,
		OldValue:     act.OldValue,
		NewValue:     act.NewValue,
		CreatedAt:    act.CreatedAt,
	})
	if err != nil {
		return nil, fmt.Errorf("canonical json: %w", err)
	}
	prevHash := ch.LastHash
	currentHash := computeHMAC(hmacKey, prevHash, canon)
	act.PrevHash = &prevHash
	act.CurrentHash = currentHash

	if prevHash == "" {
		act.PrevHash = nil
	}

	_, err = tx.Exec(
		`INSERT INTO activities (id, issue_id, actor_id, scope, event_type, field_changed, old_value, new_value, created_at, prev_hash, current_hash)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		act.ID, act.IssueID, act.ActorID, act.Scope, act.EventType, act.FieldChanged,
		act.OldValue, act.NewValue, act.CreatedAt, act.PrevHash, act.CurrentHash,
	)
	if err != nil {
		return nil, fmt.Errorf("insert activity: %w", err)
	}

	_, err = tx.Exec(
		"UPDATE chain_meta SET last_hash = ?, last_activity_id = ? WHERE id = 1",
		currentHash, act.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("update chain head: %w", err)
	}

	return act, nil
}

func CreateGenesis(tx *sql.Tx, hmacKey []byte, installID string) error {
	now := NowMS()

	var existingHash string
	err := tx.QueryRow("SELECT last_hash FROM chain_meta WHERE id = 1").Scan(&existingHash)
	if err == nil && existingHash != "" {
		return fmt.Errorf("genesis already exists")
	}

	_, err = tx.Exec(
		"INSERT OR IGNORE INTO actors (id, name, kind, token_hash, capabilities, enabled, created_at, updated_at) VALUES (?, ?, 'user', ?, '{}', 1, ?, ?)",
		installID, "system", installID, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert system actor: %w", err)
	}

	id := NewUUIDv7()
	act := &canonicalActivity{
		ID:           id,
		IssueID:      nil,
		ActorID:      installID,
		Scope:        "system",
		EventType:    "chain_genesis",
		FieldChanged: "",
		OldValue:     nil,
		NewValue:     nil,
		CreatedAt:    now,
	}
	canon, err := canonicalJSON(act)
	if err != nil {
		return err
	}
	currentHash := computeHMAC(hmacKey, "", canon)

	_, err = tx.Exec(
		`INSERT INTO activities (id, issue_id, actor_id, scope, event_type, field_changed, old_value, new_value, created_at, prev_hash, current_hash)
		 VALUES (?, NULL, ?, 'system', 'chain_genesis', '', NULL, NULL, ?, NULL, ?)`,
		id, installID, now, currentHash,
	)
	if err != nil {
		return fmt.Errorf("insert genesis: %w", err)
	}

	_, err = tx.Exec(
		"INSERT OR REPLACE INTO chain_meta (id, install_id, last_hash, last_activity_id, created_at) VALUES (1, ?, ?, ?, ?)",
		installID, currentHash, id, now,
	)
	if err != nil {
		return fmt.Errorf("update chain meta for genesis: %w", err)
	}

	return nil
}

type VerifyResult struct {
	Ok                    bool
	VerifiedCount         int
	FirstBrokenActivityID *string
	BrokenCount           int
	AffectedIssueIDs      []string
}

func VerifyChain(db *sql.DB, hmacKey []byte) (*VerifyResult, error) {
	result := &VerifyResult{Ok: true}

	var installID string
	err := db.QueryRow("SELECT install_id FROM chain_meta WHERE id = 1").Scan(&installID)
	if err != nil {
		return nil, fmt.Errorf("read chain_meta: %w", err)
	}

	rows, err := db.Query(
		"SELECT id, issue_id, actor_id, scope, event_type, field_changed, old_value, new_value, created_at, prev_hash, current_hash FROM activities ORDER BY rowid",
	)
	if err != nil {
		return nil, fmt.Errorf("query activities: %w", err)
	}
	defer rows.Close()

	var prevHash string
	var prevID string
	for rows.Next() {
		var a proto.Activity
		var prevHashNS sql.NullString
		var currentHash string
		err := rows.Scan(&a.ID, &a.IssueID, &a.ActorID, &a.Scope, &a.EventType, &a.FieldChanged,
			&a.OldValue, &a.NewValue, &a.CreatedAt, &prevHashNS, &currentHash)
		if err != nil {
			return nil, fmt.Errorf("scan activity: %w", err)
		}

		if prevHashNS.Valid {
			a.PrevHash = &prevHashNS.String
		}
		a.CurrentHash = currentHash

		result.VerifiedCount++

		if a.PrevHash == nil && prevHash == "" {
			canon, err := canonicalJSON(&canonicalActivity{
				ID: a.ID, IssueID: a.IssueID, ActorID: a.ActorID, Scope: a.Scope,
				EventType: a.EventType, FieldChanged: a.FieldChanged, OldValue: a.OldValue,
				NewValue: a.NewValue, CreatedAt: a.CreatedAt,
			})
			if err != nil {
				return nil, err
			}
			expected := computeHMAC(hmacKey, "", canon)
			if !hmacHexEqual(expected, a.CurrentHash) {
				result.Ok = false
				result.BrokenCount++
				if result.FirstBrokenActivityID == nil {
					result.FirstBrokenActivityID = &a.ID
				}
				if a.IssueID != nil {
					result.AffectedIssueIDs = append(result.AffectedIssueIDs, *a.IssueID)
				}
			}
		} else {
			if prevHashNS.String != prevHash {
				result.Ok = false
				result.BrokenCount++
				if result.FirstBrokenActivityID == nil {
					result.FirstBrokenActivityID = &a.ID
				}
				if a.IssueID != nil {
					result.AffectedIssueIDs = append(result.AffectedIssueIDs, *a.IssueID)
				}
				prevHash = currentHash
				prevID = a.ID
				continue
			}
			canon, err := canonicalJSON(&canonicalActivity{
				ID: a.ID, IssueID: a.IssueID, ActorID: a.ActorID, Scope: a.Scope,
				EventType: a.EventType, FieldChanged: a.FieldChanged, OldValue: a.OldValue,
				NewValue: a.NewValue, CreatedAt: a.CreatedAt,
			})
			if err != nil {
				return nil, err
			}
			expected := computeHMAC(hmacKey, prevHash, canon)
			if !hmacHexEqual(expected, a.CurrentHash) {
				result.Ok = false
				result.BrokenCount++
				if result.FirstBrokenActivityID == nil {
					result.FirstBrokenActivityID = &a.ID
				}
				if a.IssueID != nil {
					result.AffectedIssueIDs = append(result.AffectedIssueIDs, *a.IssueID)
				}
			}
			if result.Ok && prevID == "" {
				result.Ok = false
			}
		}

		prevHash = currentHash
		prevID = a.ID
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}

	var metaLastHash string
	err = db.QueryRow("SELECT last_hash FROM chain_meta WHERE id = 1").Scan(&metaLastHash)
	if err != nil {
		return nil, fmt.Errorf("read chain_meta last_hash: %w", err)
	}

	if !hmacHexEqual(prevHash, metaLastHash) {
		result.Ok = false
	}

	return result, nil
}
