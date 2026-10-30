package engine

import (
	"encoding/json"
	"testing"
)

func TestDiplomaticHistoryWarChronologyWithoutLegacyWarClockPin(t *testing.T) {
	state, err := InitializeDiplomaticHistory(aiCityObservationFixture())
	if err != nil {
		t.Fatal(err)
	}
	c := fixtureCommand()
	c.Type = CommandSetWar
	c.Payload = json.RawMessage(`{"target_player_id":"player-b","at_war":true}`)
	next, events, _, err := Apply(state, c, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if events[0].AIObservations == nil || len(events[0].AIObservations.Diplomacy) != 1 || events[0].AIObservations.Diplomacy[0].Kind != "war" {
		t.Fatal("actual war omitted")
	}
	_, events, _, err = Apply(next, c, next.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("repeated war fabricated transition", err)
	}
	c.Payload = json.RawMessage(`{"target_player_id":"player-b","at_war":false}`)
	_, events, _, err = Apply(next, c, next.Rules, fixtureSources())
	if err != nil || events[0].AIObservations == nil || events[0].AIObservations.Diplomacy[0].Kind != "peace" {
		t.Fatal("actual end omitted", err)
	}
}
