package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/toman92/beart/internal/proto"
)

const defaultLabelColor = "#888888"

type defaultProjectLabel struct {
	name  string
	color string
}

// defaultProjectLabels are seeded on project.create when seed_labels is true (default).
var defaultProjectLabels = []defaultProjectLabel{
	{name: "bug", color: "#d73a4a"},
	{name: "feature", color: "#0066cc"},
	{name: "docs", color: "#aaaaaa"},
	{name: "ci", color: "#00ffff"},
	{name: "ops", color: "#aaaa00"},
	{name: "cli", color: "#00ff00"},
	{name: "core", color: "#ff0000"},
	{name: "daemon", color: "#0000ff"},
	{name: "ipc", color: "#ff8800"},
	{name: "mcp", color: "#aa00ff"},
	{name: "tui", color: "#ff00ff"},
}

func projectSeedLabels(enabled *bool) bool {
	if enabled == nil {
		return true
	}
	return *enabled
}

func (w *Writer) seedDefaultLabels(tx *sql.Tx, projectID, actorID string) *proto.RPCError {
	for _, dl := range defaultProjectLabels {
		if _, rpcErr := w.ensureLabel(tx, projectID, dl.name, dl.color, actorID); rpcErr != nil {
			return rpcErr
		}
	}
	return nil
}

func normalizeLabelName(name string) (string, *proto.RPCError) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", proto.ErrValidation("name", "required")
	}
	return strings.ToLower(trimmed), nil
}

func isUniqueConstraint(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func (w *Writer) getLabelByProjectAndName(tx *sql.Tx, projectID, name string) (*proto.Label, error) {
	return w.store.GetLabelByProjectAndName(tx, projectID, name)
}

func (w *Writer) ensureLabel(tx *sql.Tx, projectID, name, color, actorID string) (*proto.Label, *proto.RPCError) {
	if color == "" {
		color = defaultLabelColor
	}
	if existing, err := w.getLabelByProjectAndName(tx, projectID, name); err == nil {
		return existing, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, proto.ErrInternal(err.Error())
	}

	now := NowMS()
	label := &proto.Label{
		ID:        NewUUIDv7(),
		ProjectID: projectID,
		Name:      name,
		Color:     color,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := w.store.CreateLabel(tx, label); err != nil {
		if isUniqueConstraint(err) {
			if existing, getErr := w.getLabelByProjectAndName(tx, projectID, name); getErr == nil {
				return existing, nil
			}
		}
		return nil, toRPC(err)
	}
	act := &proto.Activity{
		ID:        NewUUIDv7(),
		IssueID:   nil,
		ActorID:   actorID,
		Scope:     "system",
		EventType: "create_label",
		CreatedAt: now,
	}
	if rpcErr := w.appendAudit(tx, act); rpcErr != nil {
		return nil, rpcErr
	}
	return label, nil
}

func (w *Writer) resolveLabelIDs(
	tx *sql.Tx,
	projectID string,
	ids []string,
	names []string,
	actorID string,
) ([]string, *proto.RPCError) {
	seen := make(map[string]struct{}, len(ids)+len(names))
	out := make([]string, 0, len(ids)+len(names))

	for _, id := range ids {
		if id == "" {
			return nil, proto.ErrValidation("labels", "empty label id")
		}
		label, err := w.store.GetLabel(tx, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, proto.ErrValidation("labels", fmt.Sprintf("unknown label id %q", id))
			}
			return nil, proto.ErrInternal(err.Error())
		}
		if label.ProjectID != projectID {
			return nil, proto.ErrValidation("labels", fmt.Sprintf("label %q does not belong to project", id))
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}

	for _, raw := range names {
		name, rpcErr := normalizeLabelName(raw)
		if rpcErr != nil {
			return nil, proto.ErrValidation("label_names", rpcErr.Message)
		}
		label, rpcErr := w.ensureLabel(tx, projectID, name, defaultLabelColor, actorID)
		if rpcErr != nil {
			return nil, rpcErr
		}
		if _, ok := seen[label.ID]; ok {
			continue
		}
		seen[label.ID] = struct{}{}
		out = append(out, label.ID)
	}
	return out, nil
}

func (w *Writer) resolveLabelNamesToIDs(tx *sql.Tx, projectID string, names []string) ([]string, *proto.RPCError) {
	out := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, raw := range names {
		name, rpcErr := normalizeLabelName(raw)
		if rpcErr != nil {
			return nil, proto.ErrValidation("label_names", rpcErr.Message)
		}
		label, err := w.getLabelByProjectAndName(tx, projectID, name)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, proto.ErrValidation("label_names", fmt.Sprintf("unknown label name %q", name))
			}
			return nil, proto.ErrInternal(err.Error())
		}
		if _, ok := seen[label.ID]; ok {
			continue
		}
		seen[label.ID] = struct{}{}
		out = append(out, label.ID)
	}
	return out, nil
}
