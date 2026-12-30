package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/toman92/beart/internal/proto"
)

type rotateCaller struct{ call string }

func (r *rotateCaller) Call(_ context.Context, method string, params, _ any) error {
	data, err := json.Marshal(params)
	r.call = method + " " + string(data)
	return err
}

func TestRotateTokenMethod(t *testing.T) {
	for kind, want := range map[proto.ActorKind]string{
		proto.ActorKindUser:  `user.rotate_token {"id":"X"}`,
		proto.ActorKindAgent: `agent.rotate_token {"id":"X"}`,
	} {
		c := &rotateCaller{}
		if _, err := rotateToken(context.Background(), c, kind, "X"); err != nil {
			t.Fatal(err)
		}
		if c.call != want {
			t.Errorf("%s: call = %q, want %q", kind, c.call, want)
		}
	}
}

func TestPrintRotatedToken(t *testing.T) {
	const placeholder = "NEW-TOKEN"
	for _, self := range []bool{false, true} {
		var buf bytes.Buffer
		printRotatedToken(&buf, proto.RotateTokenResult{ID: "X", Name: "alice", Kind: proto.ActorKindUser, Token: placeholder}, self)
		out := buf.String()
		if n := strings.Count(out, placeholder); n != 1 {
			t.Errorf("token printed %d times, want once", n)
		}
		for _, want := range []string{`User "alice"`, "WARNING: This token will NOT be shown again", "previous token is now invalid"} {
			if !strings.Contains(out, want) {
				t.Errorf("output %q missing %q", out, want)
			}
		}
		if got := strings.Contains(out, "config.toml"); got != self {
			t.Errorf("self=%v: stale credentials hint shown = %v", self, got)
		}
	}
}
