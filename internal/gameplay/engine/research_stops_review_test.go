package engine

import (
	"encoding/json"
	"testing"
)

func TestResearchStopReciprocalRowsCancelBothAndReacceptOnlyReplacesItsDirection(t *testing.T) {
	state := researchStopsFixture(t)
	state = researchStopCommand(t, state, "player-a", CommandEstablishContact, map[string]string{"target_player_id": "player-b"})
	for i, kind := range []string{"offer-stop-research", "request-stop-research"} {
		id := []string{"offer", "request"}[i]
		state = researchStopCommand(t, state, "player-a", CommandProposeAgreement, map[string]string{"proposal_id": id, "target_player_id": "player-b", "kind": kind, "advance_id": "Z"})
		state = researchStopCommand(t, state, "player-b", CommandRespondAgreement, map[string]any{"proposal_id": id, "accept": true})
	}
	if len(relationForPlayers(state, "player-a", "player-b").ResearchStops) != 2 {
		t.Fatal("directional reciprocal promises collapsed")
	}
	state = researchStopCommand(t, state, "player-b", CommandCancelResearchStop, map[string]string{"target_player_id": "player-a"})
	for _, stop := range relationForPlayers(state, "player-a", "player-b").ResearchStops {
		if stop.EndedTurn == nil || *stop.EndedTurn != state.Phase.Turn {
			t.Fatal("CancelAgreement did not visit both source directional slots")
		}
	}
	state = researchStopCommand(t, state, "player-a", CommandRoundComplete, map[string]any{})
	state = researchStopCommand(t, state, "player-a", CommandProposeAgreement, map[string]string{"proposal_id": "renew", "target_player_id": "player-b", "kind": "offer-stop-research", "advance_id": "A"})
	state = researchStopCommand(t, state, "player-b", CommandRespondAgreement, map[string]any{"proposal_id": "renew", "accept": true})
	for _, stop := range relationForPlayers(state, "player-a", "player-b").ResearchStops {
		if stop.ResearcherID == "player-a" {
			if stop.EndedTurn != nil || stop.StartedTurn != state.Phase.Turn || stop.AdvanceID != "A" {
				t.Fatal("new accepted matrix row did not replace own prior promise")
			}
		} else if stop.EndedTurn == nil || *stop.EndedTurn == state.Phase.Turn {
			t.Fatal("reaccept rebound independent opposite promise")
		}
	}
	clone := cloneStateForNormalization(state)
	for i := range clone.Diplomacy[0].ResearchStops {
		if clone.Diplomacy[0].ResearchStops[i].EndedTurn != nil {
			*clone.Diplomacy[0].ResearchStops[i].EndedTurn = 999
		}
	}
	for _, stop := range state.Diplomacy[0].ResearchStops {
		if stop.EndedTurn != nil && *stop.EndedTurn == 999 {
			t.Fatal("normalization aliased ordinary agreement history")
		}
	}
}
func TestResearchStopClosedMetadataAndForeignFutureDatesReject(t *testing.T) {
	for _, raw := range []string{`{}`, `{"version":"ctp2-source-research-stop-agreements-v1","researcher_id":"player-a","partner_id":"player-b","advance_id":"Z","ended_turn":null}`, `{"version":"ctp2-source-research-stop-agreements-v1","researcher_id":"player-a","partner_id":"player-b","advance_id":"Z","started_turn":null,"ended_turn":null}`, `{"version":"ctp2-source-research-stop-agreements-v1","researcher_id":"player-a","partner_id":"player-b","advance_id":"Z","started_turn":1,"ended_turn":null,"started_turn":2}`, `{"version":"ctp2-source-research-stop-agreements-v1","researcher_id":"player-a","partner_id":"player-b","advance_id":"Z","started_turn":1,"ended_turn":null,"future":1}`} {
		var stop ResearchStopAgreement
		if err := json.Unmarshal([]byte(raw), &stop); err == nil {
			t.Fatal("closed stop metadata defaulted missing/null/duplicate/unknown field")
		}
	}
	state := researchStopsFixture(t)
	state = researchStopCommand(t, state, "player-a", CommandEstablishContact, map[string]string{"target_player_id": "player-b"})
	state = researchStopCommand(t, state, "player-a", CommandProposeAgreement, map[string]string{"proposal_id": "stop", "target_player_id": "player-b", "kind": "offer-stop-research", "advance_id": "Z"})
	state = researchStopCommand(t, state, "player-b", CommandRespondAgreement, map[string]any{"proposal_id": "stop", "accept": true})
	for _, kind := range []string{"future-start", "past-end", "future-end", "foreign-player", "missing-advance", "duplicate-direction", "unbound-version"} {
		t.Run(kind, func(t *testing.T) {
			changed, err := canonicalClone(state)
			if err != nil {
				t.Fatal(err)
			}
			row := &changed.Diplomacy[0].ResearchStops[0]
			switch kind {
			case "future-start":
				row.StartedTurn = changed.Phase.Turn + 1
			case "past-end":
				end := row.StartedTurn - 1
				row.EndedTurn = &end
			case "future-end":
				end := changed.Phase.Turn + 1
				row.EndedTurn = &end
			case "foreign-player":
				row.PartnerID = "unknown"
			case "missing-advance":
				row.AdvanceID = "missing"
			case "duplicate-direction":
				changed.Diplomacy[0].ResearchStops = append(changed.Diplomacy[0].ResearchStops, *row)
			case "unbound-version":
				changed.ResearchStopsVersion = ""
			}
			if err := ValidateState(changed); err == nil {
				t.Fatal("invalid native clock/identity/direction/history admitted", kind)
			}
		})
	}
}
