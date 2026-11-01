package engine

import (
	"encoding/json"
	"testing"
)

func TestDiplomaticThreatActiveCapacity128ActualHistoryRejects129Atomically(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			s, p := diplomaticProtocolFixture(t)
			for n := range s.Players {
				s.Players[n].Controller = controller
			}
			var err error
			s, err = InitializeDiplomaticProtocol(s, p)
			if err != nil {
				t.Fatal(err)
			}
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandEstablishContact, `{"target_player_id":"player-b"}`)
			for n := 0; n < NativeDiplomaticActiveThreatCapacity; n++ {
				s = activeNativeThreatFixture(t, s, "player-a", "player-b", "declare-war")
			}
			if nativeActiveThreatCount(s.DiplomaticProtocol, "player-a") != 128 {
				t.Fatal("actual accepted threats were replaced/pruned")
			}
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			s, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			id, _ := NativeDiplomaticProposalID(1, 2, 129)
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandProposeAgreement, `{"proposal_id":"`+id+`","target_player_id":"player-b","kind":"trade"}`)
			s = applyNativeDiplomaticFixture(t, s, "player-b", CommandRespondAgreement, `{"proposal_id":"`+id+`","accept":false}`)
			s = applyNativeDiplomaticFixture(t, s, "player-a", CommandThreatenAgreement, `{"proposal_id":"`+id+`","threat":{"kind":"declare-war"}}`)
			before, _ := CanonicalStateJSON(s)
			calls := s.RetailRNG.Calls
			c := fixtureCommand()
			c.ActorPlayerID = "player-b"
			c.Type = CommandRespondThreat
			c.Payload = json.RawMessage(`{"proposal_id":"` + id + `","accept":false}`)
			if _, _, _, err := Apply(s, c, s.Rules, fixtureSources()); err == nil {
				t.Fatal("129th activation accepted beyond declared native safe bound")
			}
			after, _ := CanonicalStateJSON(s)
			if string(before) != string(after) || s.RetailRNG.Calls != calls {
				t.Fatal("capacity reject partially charged history/body/RNG")
			}
		})
	}
}
