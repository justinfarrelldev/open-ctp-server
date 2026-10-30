package engine

import (
	"encoding/json"
	"testing"
)

func TestDiplomaticHistoryVersionCannotUseNullDuplicateOrUnknown(t *testing.T) {
	for _, raw := range []string{`{"diplomatic_history_version":null}`, `{"diplomatic_history_version":"ctp2-ai-own-diplomatic-events-v1","diplomatic_history_version":""}`} {
		var c AIControlState
		if err := json.Unmarshal([]byte(raw), &c); err == nil {
			t.Fatal("malformed new version became omitted legacy", raw)
		}
	}
}
func TestDiplomaticHistoryTraceCopiesAndDiscardsInjectedFacts(t *testing.T) {
	state, err := InitializeDiplomaticHistory(aiCityObservationFixture())
	if err != nil {
		t.Fatal(err)
	}
	recordAIDiplomaticObservation(&state, AIDiplomaticObservation{Kind: "contact", FromPlayerID: "player-a", ToPlayerID: "player-b"})
	var copied State
	copyAIObservationTrace(&copied, state)
	copied.AIObservationTrace.diplomacy[0].FromPlayerID = "CANARY"
	if state.AIObservationTrace.diplomacy[0].FromPlayerID == "CANARY" {
		t.Fatal("trial journal aliases parent")
	}
	c := fixtureCommand()
	c.Type = CommandEstablishContact
	c.Payload = json.RawMessage(`{"target_player_id":"player-b"}`)
	_, events, _, err := Apply(state, c, state.Rules, fixtureSources())
	if err != nil || len(events[0].AIObservations.Diplomacy) != 1 {
		t.Fatal("injected trace escaped initial clone", err)
	}
}
