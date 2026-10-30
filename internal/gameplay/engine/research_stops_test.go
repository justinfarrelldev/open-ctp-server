package engine

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func researchStopsFixture(t *testing.T) State {
	t.Helper()
	state := nativeResearchOfferFixture(t)
	r := mustNativeGoalRules(t, state)
	r.ResearchStopsVersion = rules.OriginalResearchStopsVersion
	for i := range r.Advances {
		r.Advances[i].Cost = 1000
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state, err = InitializeResearchStops(state)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
func researchStopCommand(t *testing.T, state State, actor, kind string, body any) State {
	t.Helper()
	raw, _ := json.Marshal(body)
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-" + kind + "-" + actor, ActorPlayerID: actor, Type: kind, Payload: raw}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func TestResearchStopActualOfferRequestAcceptanceClockDirectionWarAndCancellation(t *testing.T) {
	for _, kind := range []string{"offer-stop-research", "request-stop-research"} {
		t.Run(kind, func(t *testing.T) {
			state := researchStopsFixture(t)
			state = researchStopCommand(t, state, "player-a", CommandEstablishContact, map[string]string{"target_player_id": "player-b"})
			state = researchStopCommand(t, state, "player-a", CommandProposeAgreement, map[string]string{"proposal_id": "stop", "target_player_id": "player-b", "kind": kind, "advance_id": "Z"})
			if len(state.Diplomacy[0].ResearchStops) != 0 {
				t.Fatal("unaccepted proposal established a research promise")
			}
			state = researchStopCommand(t, state, "player-b", CommandRespondAgreement, map[string]any{"proposal_id": "stop", "accept": true})
			relation := relationForPlayers(state, "player-a", "player-b")
			if len(relation.ResearchStops) != 1 {
				t.Fatal("accepted stop not persisted")
			}
			stop := relation.ResearchStops[0]
			researcher, partner := "player-a", "player-b"
			if kind == "request-stop-research" {
				researcher, partner = partner, researcher
			}
			if stop.ResearcherID != researcher || stop.PartnerID != partner || stop.AdvanceID != "Z" || stop.StartedTurn != state.Phase.Turn || stop.EndedTurn != nil {
				t.Fatal("native OFFER/REQUEST reciprocal direction/acceptance start", stop)
			}
			start := stop.StartedTurn
			state = researchStopCommand(t, state, "player-a", CommandSetWar, map[string]any{"target_player_id": "player-b", "at_war": true})
			if relationForPlayers(state, "player-a", "player-b").ResearchStops[0].EndedTurn != nil {
				t.Fatal("war invented cancellation absent from source BreakAgreements")
			}
			// Actual ordinary year completion advances duration from acceptance0 to1.
			state = researchStopCommand(t, state, "player-a", CommandRoundComplete, map[string]any{})
			if state.Phase.Turn-start != 1 {
				t.Fatal("native clock is not currentRound-start")
			}
			state = researchStopCommand(t, state, "player-a", CommandCancelResearchStop, map[string]string{"target_player_id": "player-b"})
			ended := relationForPlayers(state, "player-a", "player-b").ResearchStops[0].EndedTurn
			if ended == nil || *ended != state.Phase.Turn {
				t.Fatal("actual cancellation end missing")
			}
			raw, _ := CanonicalStateJSON(state)
			loaded, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			loaded = researchStopCommand(t, loaded, "player-a", CommandRoundComplete, map[string]any{})
			again := researchStopCommand(t, loaded, "player-a", CommandCancelResearchStop, map[string]string{"target_player_id": "player-b"})
			if got := relationForPlayers(again, "player-a", "player-b").ResearchStops[0].EndedTurn; got == nil || *got != *ended {
				t.Fatal("repeat cancellation rebound observed end")
			}
		})
	}
}
func TestResearchStopOldBaselineUntrackedTermsAndMalformedDatesRejectWithoutMutation(t *testing.T) {
	for _, kind := range []string{"no-baseline", "missing-advance", "foreign-advance", "nonstop-unused-term", "self", "unsupported"} {
		t.Run(kind, func(t *testing.T) {
			state := researchStopsFixture(t)
			state = researchStopCommand(t, state, "player-a", CommandEstablishContact, map[string]string{"target_player_id": "player-b"})
			payload := map[string]string{"proposal_id": "stop", "target_player_id": "player-b", "kind": "offer-stop-research", "advance_id": "Z"}
			switch kind {
			case "no-baseline":
				state.ResearchStopsVersion = ""
			case "missing-advance":
				delete(payload, "advance_id")
			case "foreign-advance":
				payload["advance_id"] = "missing"
			case "nonstop-unused-term":
				payload["kind"] = "trade"
			case "self":
				payload["target_player_id"] = "player-a"
			case "unsupported":
				payload["kind"] = "unknown"
			}
			before, _ := CanonicalStateJSON(state)
			body, _ := json.Marshal(payload)
			if _, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "bad-stop", ActorPlayerID: "player-a", Type: CommandProposeAgreement, Payload: body}, state.Rules, fixtureSources()); err == nil {
				t.Fatal("invalid/old stop authority accepted", kind)
			}
			after, _ := CanonicalStateJSON(state)
			if !bytes.Equal(before, after) {
				t.Fatal("rejected stop request mutated state")
			}
		})
	}
	late := researchStopsFixture(t)
	late.ResearchStopsVersion = ""
	late.Revision = 1
	if _, err := InitializeResearchStops(late); err == nil {
		t.Fatal("old populated history silently baselined")
	}
}
