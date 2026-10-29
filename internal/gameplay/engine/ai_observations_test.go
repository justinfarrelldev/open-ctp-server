package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func aiCityObservationFixture() State {
	state := aiWorkFixture()
	state.Tiles = []Tile{{ID: "home", X: 0, Y: 0, Terrain: TerrainPlains, Open: true}, {ID: "foreign", X: 20, Y: 0, Terrain: TerrainPlains, Open: true}}
	state.Units = []Unit{{ID: "settler", OwnerID: "player-a", TileID: "home", Domain: DomainLand, Movement: 1, Health: 10, MaxHealth: 10, Effects: []Effect{{ID: "settler", Kind: EffectSettler}}}}
	return state
}
func aiFoundCityCommand() Command {
	command := fixtureCommand()
	command.Type = CommandFoundCity
	command.Payload = json.RawMessage(`{"unit_id":"settler","city_id":"own-city","name":"Own City"}`)
	return command
}
func TestAcceptedOwnCityEventsArePinnedOrderedAndDoNotChangeAuthorityRNG(t *testing.T) {
	// Source SettleMap city-created/growth/killed callbacks need the actual owned
	// chronology, not a later collapsed snapshot. Ordinary founding remains sole
	// authority; optional private event facts are emitted only on acceptance.
	state := aiCityObservationFixture()
	next, events, _, err := Apply(state, aiFoundCityCommand(), state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].AIObservations == nil {
		t.Fatal("accepted owned founding omitted private observation batch")
	}
	batch := events[0].AIObservations
	if batch.Schema != AIObservationVersion || batch.GameID != 7 || batch.RulesHash != state.Rules.ContentHash || batch.CatalogHash != state.AIControl.CatalogHash || len(batch.Cities) != 1 {
		t.Fatalf("private observation pins=%+v", batch)
	}
	city := batch.Cities[0]
	if city.Kind != AICityCreated || city.PlayerID != "player-a" || city.CityID != "own-city" || city.TileID != "home" || !city.PositionKnown || city.X != 0 || city.Y != 0 || city.Population != 1 || city.Ordinal != 0 {
		t.Fatalf("owned callback=%+v", city)
	}
	if !reflect.DeepEqual(next.RNG, state.RNG) || len(state.Cities) != 0 || state.AIObservationTrace != nil || next.AIObservationTrace != nil {
		t.Fatal("journal consumed RNG/mutated caller/leaked transient trace")
	}
	raw, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	var restored []Event
	if err := json.Unmarshal(raw, &restored); err != nil || !reflect.DeepEqual(events[0].AIObservations, restored[0].AIObservations) {
		t.Fatal("durable event observation restart changed facts")
	}
}
func TestLegacyAndHumanCityChangesDoNotGainAIPolicyOrJournal(t *testing.T) {
	state := aiCityObservationFixture()
	state.AIControl = nil
	_, events, _, err := Apply(state, aiFoundCityCommand(), state.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("legacy command silently enabled private event policy")
	}
	state = aiCityObservationFixture()
	for index := range state.Players {
		if state.Players[index].ID == "player-a" {
			state.Players[index].Controller = ControllerHuman
		}
	}
	_, events, _, err = Apply(state, aiFoundCityCommand(), state.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil {
		t.Fatal("human owned cities emitted AI-private history")
	}
	state = aiCityObservationFixture()
	command := aiFoundCityCommand()
	command.Payload = json.RawMessage(`{"unit_id":"missing","city_id":"own-city","name":"Own City"}`)
	if _, events, _, err := Apply(state, command, state.Rules, fixtureSources()); err == nil || events != nil || state.AIObservationTrace != nil {
		t.Fatal("rejected mutation published/retained private chronology")
	}
}
