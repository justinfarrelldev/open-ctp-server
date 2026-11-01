package engine

import (
	"encoding/json"
	"testing"
)

func TestDiplomaticEmbargoRealTradePermissionRoutesAndPactCancellation(t *testing.T) {
	s, p := diplomaticProtocolFixture(t)
	var err error
	s, err = InitializeDiplomaticProtocol(s, p)
	if err != nil {
		t.Fatal(err)
	}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
	id, _ := NativeDiplomaticProposalID(1, 2, 1)
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"trade"}`)
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":true}`)
	s.Cities = []City{{ID: "a-city", OwnerID: "player-a", TileID: "tile-a", Population: 1}, {ID: "b-city", OwnerID: "player-b", TileID: "tile-b", Population: 1}}
	s = applyNativeDiplomaticFixture(t, s, "player-a", CommandCreateTradeRoute, `{"source_city_id":"a-city","destination_city_id":"b-city"}`)
	if len(s.TradeRoutes) != 1 {
		t.Fatal("fixture has no actual route")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandSetEmbargo, `{"target_player_id":"player-a","embargo":true}`)
	if len(s.TradeRoutes) != 0 || NativeDiplomaticPactActive(s, "player-a", "player-b", "trade") {
		t.Fatal("embargo was a bookkeeping flag without actual shared effects")
	}
	c := fixtureCommand()
	c.Type = CommandCreateTradeRoute
	c.Payload = json.RawMessage(`{"source_city_id":"a-city","destination_city_id":"b-city"}`)
	if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
		t.Fatal("opposite-direction embargo bypassed ordinary foreign trade authority")
	}
	s = applyNativeDiplomaticFixture(t, s, "player-b", CommandSetEmbargo, `{"target_player_id":"player-a","embargo":false}`)
	if len(s.TradeRoutes) != 0 || NativeDiplomaticPactActive(s, "player-a", "player-b", "trade") {
		t.Fatal("ending embargo resurrected removed routes/pacts")
	}
}
