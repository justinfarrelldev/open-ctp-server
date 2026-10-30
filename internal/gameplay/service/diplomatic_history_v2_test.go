package service

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

func TestDiplomaticV2OwnerBoundaryAndPrewarAdmission(t *testing.T) {
	raw := []byte(`{"player_id":"own","turn":2,"kind":"turn-start","from_player_id":"own","to_player_id":"own","proposal_id":"","term":"","advance_id":"","created_turn":0,"accept":false}`)
	if _, err := admitActorDiplomaticFactV2(raw, "own", 0, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := admitActorDiplomaticFact(raw, "own", 0, 2); err == nil {
		t.Fatal("V1 admitted V2 turn boundary")
	}
	if err := engine.ValidateAIDiplomaticObservationV2(engine.AIDiplomaticObservation{PlayerID: "own", Turn: 2, Kind: "hot-attack", FromPlayerID: "enemy", ToPlayerID: "own"}, "own", 2); err == nil {
		t.Fatal("missing prewar evidence became no war")
	}
}

func TestDiplomaticV2ResponseRequiresClosedActualPairEvidence(t *testing.T) {
	prefix := `{"player_id":"own","turn":2,"kind":"responded","from_player_id":"enemy","to_player_id":"own","proposal_id":"p","term":"peace","advance_id":"","created_turn":1,"accept":true`
	good := []byte(prefix + `,"evidence":{"war":false,"peace":true,"trade":false}}`)
	if _, err := admitActorDiplomaticFactV2(good, "own", 0, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := admitActorDiplomaticFact(good, "own", 0, 2); err == nil {
		t.Fatal("V1 response acquired V2 shape")
	}
	for _, suffix := range []string{`}`, `,"evidence":null}`, `,"evidence":{"war":false,"peace":true}}`, `,"evidence":{"war":false,"peace":true,"trade":false,"private_personality":"CANARY"}}`, `,"evidence":{"war":false,"peace":true,"trade":false,"war":true}}`} {
		if _, err := admitActorDiplomaticFactV2([]byte(prefix+suffix), "own", 0, 2); err == nil {
			t.Fatal("unproved response pair admitted", suffix)
		}
	}
}
