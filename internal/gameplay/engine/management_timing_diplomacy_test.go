package engine

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestManagementTimingDiplomacyUsesActualSharedBodiesAndNormalCloseout(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			t.Run(mode+"/"+controller, func(t *testing.T) {
				s := managementTimingState(t, mode, controller, true)
				s.Players[1].Controller = controller
				turn := s.Phase.Turn
				n := 0
				apply := func(actor, kind string, body any) []Event {
					t.Helper()
					n++
					raw, _ := json.Marshal(body)
					next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: fmt.Sprintf("diplomatic-management-%d", n), ActorPlayerID: actor, Type: kind, Payload: raw}, s.Rules, fixtureSources())
					if err != nil {
						t.Fatal(kind, err)
					}
					s = next
					return events
				}
				events := apply("player-a", CommandEstablishContact, map[string]string{"target_player_id": "player-b"})
				if events[0].Type != EventContactEstablished || len(s.Diplomacy) != 1 || !s.Diplomacy[0].Contact {
					t.Fatal("contact not executed")
				}
				events = apply("player-a", CommandProposeAgreement, map[string]string{"target_player_id": "player-b", "proposal_id": "trade-proposal", "kind": "trade"})
				if events[0].Type != EventAgreementProposed || len(s.Proposals) != 1 || s.Proposals[0].CreatedTurn != turn || len(s.Policy.Queue) != 0 || s.Policy.Deadline != nil {
					t.Fatal("proposal queued/deadline started")
				}
				// Actual normal closeout, not a bookkeeping carrier: source A is finished.
				close := CommandPass
				if mode == "simultaneous" || mode == "hybrid" {
					close = CommandRoundComplete
				}
				apply("player-a", close, map[string]any{})
				events = apply("player-b", CommandRespondAgreement, map[string]any{"proposal_id": "trade-proposal", "accept": true})
				if events[0].Type != EventAgreementResponded || len(s.Proposals) != 0 || !s.Diplomacy[0].Trade || s.Phase.Turn != turn {
					t.Fatal("eligible ordinary response not executed in current phase")
				}
				events = apply("player-b", CommandSetWar, map[string]any{"target_player_id": "player-a", "at_war": true})
				if events[0].Type != "war.state_changed" || len(s.Policy.Wars) != 1 || len(s.Policy.Queue) != 0 {
					t.Fatal("war body deferred or phase queue changed", events[0].Type)
				}
			})
		}
	}
}
