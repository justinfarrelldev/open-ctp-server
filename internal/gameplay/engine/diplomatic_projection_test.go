package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestOwnNativeDiplomacyProjectionHasNoCounterpartPoliciesOrThreatAttempts(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	id, _ := NativeDiplomaticProposalID(1, 2, 1)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"trade"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandThreatenAgreement, `{"proposal_id":"`+id+`","threat":{"kind":"declare-war"}}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondThreat, `{"proposal_id":"`+id+`","accept":false}`)
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	own := inspector.OwnNativeDiplomacy("player-a")
	receiver := inspector.OwnNativeDiplomacy("player-b")
	if own == nil || receiver == nil || len(own.Directions) != 1 || len(own.Directions[0].OwnThreats) != 1 || len(receiver.Directions[0].OwnThreats) != 0 {
		t.Fatal("sender-private active promise leaked or was omitted", own, receiver)
	}
	raw, _ := json.Marshal(receiver)
	for _, secret := range []string{"lawful", "follow_through", "identity_hash", "P1", "has_launched"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("counterpart policy/attempt oracle leaked", string(raw))
		}
	}
	*own.Directions[0].Latest.ResolvedTurn = 99
	if *s.DiplomaticProtocol.Directions[0].Latest.ResolvedTurn != 1 {
		t.Fatal("own DTO borrowed canonical result")
	}
}
