package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

type rotateEnv struct {
	db    *DB
	store *Store
	h     *CoreHandler
	admin proto.Actor
}

func newRotateEnv(t *testing.T) *rotateEnv {
	t.Helper()
	key := []byte(strings.Repeat("k", 32))
	db := newTestDBWithKey(t, key)
	t.Cleanup(func() { db.Close() })
	store := NewStore()
	w := NewWriter(db.Writer, store, nil, key)
	w.Start()
	return &rotateEnv{
		db:    db,
		store: store,
		h:     NewCoreHandler(db, store, NewSearchEngine(), w, key),
		admin: proto.Actor{ID: newTestActor(t, db.Writer), Kind: proto.ActorKindUser, Capabilities: proto.DefaultHumanCapabilities(), Enabled: true},
	}
}

func (e *rotateEnv) call(t *testing.T, caller proto.Actor, method string, params, result any) *proto.RPCError {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	data, rpcErr := e.h.Handle(context.Background(), proto.RequestContext{Actor: caller}, proto.Request{Method: method, Params: raw})
	if rpcErr == nil && result != nil {
		if err := json.Unmarshal(data, result); err != nil {
			t.Fatal(err)
		}
	}
	return rpcErr
}

// mint creates an actor with non-default capabilities and returns its ID and token.
func (e *rotateEnv) mint(t *testing.T, kind proto.ActorKind) (id, token string) {
	t.Helper()
	method := proto.MethodAgentAdd
	if kind == proto.ActorKindUser {
		method = proto.MethodUserAdd
	}
	var added proto.AgentAddResult
	caps := &proto.CapabilitySet{Allow: []string{"issue.*"}, Deny: []string{"issue.delete"}}
	if rpcErr := e.call(t, e.admin, method, proto.AgentAddParams{Name: "target", Capabilities: caps}, &added); rpcErr != nil {
		t.Fatalf("%s: %v", method, rpcErr)
	}
	return added.ID, added.Token
}

func hashOf(token string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(token)))
}

// checkAudit expects want events by the admin and no token or hash in any row.
func (e *rotateEnv) checkAudit(t *testing.T, event string, want int, tokens ...string) {
	t.Helper()
	rows, err := e.db.Writer.Query(`SELECT actor_id, event_type, id || '|' || COALESCE(issue_id, '') || '|' || scope || '|' ||
		field_changed || '|' || COALESCE(old_value, '') || '|' || COALESCE(new_value, '') || '|' ||
		COALESCE(prev_hash, '') || '|' || current_hash FROM activities`)
	if err != nil {
		t.Fatalf("query activities: %v", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var actorID, eventType, rest string
		if err := rows.Scan(&actorID, &eventType, &rest); err != nil {
			t.Fatal(err)
		}
		if eventType == event {
			found++
			if actorID != e.admin.ID {
				t.Errorf("%s actor_id = %s, want caller %s", event, actorID, e.admin.ID)
			}
		}
		row := actorID + "|" + eventType + "|" + rest
		for _, token := range tokens {
			if strings.Contains(row, token) || strings.Contains(row, hashOf(token)) {
				t.Errorf("%s activity leaks a token or its hash", eventType)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if found != want {
		t.Errorf("%d %s activities, want %d", found, event, want)
	}
}

var rotateKinds = []struct {
	kind                         proto.ActorKind
	method, event, revoke, wrong string
}{
	{proto.ActorKindUser, proto.MethodUserRotateToken, "human_token_rotated", proto.MethodUserRevoke, proto.MethodAgentRotateToken},
	{proto.ActorKindAgent, proto.MethodAgentRotateToken, "agent_token_rotated", proto.MethodAgentRevoke, proto.MethodUserRotateToken},
}

func TestRotateToken(t *testing.T) {
	for _, tc := range rotateKinds {
		t.Run(string(tc.kind), func(t *testing.T) {
			e := newRotateEnv(t)
			id, oldToken := e.mint(t, tc.kind)
			before, err := e.store.GetActorByToken(e.db.Readers[0], hashOf(oldToken))
			if err != nil {
				t.Fatalf("lookup before rotation: %v", err)
			}

			var got proto.RotateTokenResult
			if rpcErr := e.call(t, e.admin, tc.method, proto.RotateTokenParams{ID: id}, &got); rpcErr != nil {
				t.Fatalf("%s: %v", tc.method, rpcErr)
			}
			if got.ID != id || got.Name != "target" || got.Kind != tc.kind {
				t.Errorf("result = %s %q %s", got.ID, got.Name, got.Kind)
			}
			if !strings.HasPrefix(got.Token, "bt_") || len(got.Token) != len(oldToken) || got.Token == oldToken {
				t.Fatal("result does not hold a fresh bt_ token")
			}

			after, err := e.store.GetActorByToken(e.db.Readers[0], hashOf(got.Token))
			if err != nil {
				t.Fatalf("lookup by new hash: %v", err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Errorf("actor changed: before %+v, after %+v", before, after)
			}
			if _, err := e.store.GetActorByToken(e.db.Readers[0], hashOf(oldToken)); !errors.Is(err, sql.ErrNoRows) {
				t.Errorf("lookup by old hash: error = %v, want ErrNoRows", err)
			}
			e.checkAudit(t, tc.event, 1, oldToken, got.Token)
		})
	}
}

func TestRotateTokenRejected(t *testing.T) {
	for _, tc := range rotateKinds {
		t.Run(string(tc.kind), func(t *testing.T) {
			e := newRotateEnv(t)
			id, token := e.mint(t, tc.kind)

			check := func(name, method, target string, caller proto.Actor, wantCode int) {
				t.Helper()
				rpcErr := e.call(t, caller, method, proto.RotateTokenParams{ID: target}, nil)
				if rpcErr == nil || rpcErr.Code != wantCode {
					t.Errorf("%s: error = %v, want code %d", name, rpcErr, wantCode)
				}
				if _, err := e.store.GetActorByToken(e.db.Writer, hashOf(token)); err != nil {
					t.Errorf("%s: original token no longer matches: %v", name, err)
				}
			}

			agent := proto.Actor{ID: NewUUIDv7(), Kind: proto.ActorKindAgent, Capabilities: proto.DefaultAgentCapabilities(), Enabled: true}
			check("default agent caller", tc.method, id, agent, proto.CodeCapabilityDenied)
			check("kind mismatch", tc.wrong, id, e.admin, proto.CodeValidation)
			check("unknown id", tc.method, NewUUIDv7(), e.admin, proto.CodeNotFound)
			check("empty id", tc.method, "", e.admin, proto.CodeValidation)

			if rpcErr := e.call(t, e.admin, tc.revoke, proto.AgentRevokeParams{ID: id}, nil); rpcErr != nil {
				t.Fatalf("%s: %v", tc.revoke, rpcErr)
			}
			check("revoked", tc.method, id, e.admin, proto.CodeValidation)
			actor, err := e.store.GetActor(e.db.Writer, id)
			if err != nil {
				t.Fatal(err)
			}
			if actor.Enabled {
				t.Error("rejected rotation re-enabled the actor")
			}
			e.checkAudit(t, "human_token_rotated", 0)
			e.checkAudit(t, "agent_token_rotated", 0)
		})
	}
}
