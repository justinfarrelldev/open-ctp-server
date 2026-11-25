package service

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestNativeFollowThroughBodyAndReceiptKeepExactGenerations(t *testing.T) {
	raw := json.RawMessage(`{"threats":[{"to_player_id":"b","proposal_id":"p","kind":"declare-war","id":"t","generation":9007199254740993,"from_player_id":"a","created_turn":1}],"target_player_id":"b","phase_generation":9007199254740993}`)
	want := []byte(`{"phase_generation":9007199254740993,"target_player_id":"b","threats":[{"created_turn":1,"from_player_id":"a","generation":9007199254740993,"id":"t","kind":"declare-war","proposal_id":"p","to_player_id":"b"}]}`)
	body, err := engine.NormalizeNativeSourceBodyPayload(engine.CommandDiplomaticFollowThrough, raw)
	if err != nil || !bytes.Equal(body, want) {
		t.Fatal("factory body isn't recursively canonical", string(body), err)
	}
	req := CommandRequest{Type: engine.CommandDiplomaticFollowThrough, Payload: raw}
	if got := canonicalCommandPayload(req); !bytes.Equal(got, want) {
		t.Fatal("gateway payload differs from the locked factory", string(got))
	}
	permuted := req
	permuted.Payload = want
	if payloadHash(req) != payloadHash(permuted) {
		t.Fatal("equivalent request changed the receipt key binding")
	}
	changed := req
	changed.Payload = bytes.ReplaceAll(raw, []byte("9007199254740993"), []byte("9007199254740992"))
	if payloadHash(req) == payloadHash(changed) {
		t.Fatal("receipt hash rounded distinct source generations together")
	}
}
