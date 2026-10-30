package service

import (
	"encoding/json"
	"testing"
)

func TestDiplomaticHistoryAdmissionRequiresExactOwnActualTerms(t *testing.T) {
	raw := json.RawMessage(`{"player_id":"own","turn":1,"kind":"responded","from_player_id":"other","to_player_id":"own","proposal_id":"p","term":"offer-stop-research","advance_id":"a","created_turn":1,"accept":true}`)
	f, err := admitActorDiplomaticFact(raw, "own", 0, 1)
	if err != nil || !f.Accept || f.AdvanceID != "a" {
		t.Fatal(f, err)
	}
	for _, bad := range []string{`{"player_id":"own"}`, `{"player_id":"own","turn":null}`, string(raw[:len(raw)-1]) + `,"ordinal":0}`, string(raw[:len(raw)-1]) + `,"accept":false}`} {
		if _, err := admitActorDiplomaticFact([]byte(bad), "own", 0, 1); err == nil {
			t.Fatal("bad fact accepted", bad)
		}
	}
	if _, err := admitActorDiplomaticFact(raw, "foreign", 0, 1); err == nil {
		t.Fatal("foreign evidence accepted")
	}
}
