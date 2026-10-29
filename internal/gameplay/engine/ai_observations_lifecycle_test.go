package engine

import (
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestOwnedCityJournalSeesPopulationLossAndRegrowthHiddenByFinalSnapshot(t *testing.T) {
	state := aiCityObservationFixture()
	state.Nations = []Nation{{ID: "nation-a"}, {ID: "nation-b"}}
	state.Units = append(state.Units, Unit{ID: "foreign-survivor", OwnerID: "player-b", TileID: "foreign", Domain: DomainLand, Health: 10, MaxHealth: 10})
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "settler-type", Domain: DomainLand, Movement: 1, Health: 1, ProductionCost: 1, Effects: []rules.RuntimeStarterEffect{{ID: "population-cost", Kind: EffectBuildingRemovesPopulation}}}}, Production: []rules.RuntimeProduction{{ID: "settler-type", Kind: ProductionUnit, Cost: 1}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = RulesPin{Version: rules.CTP2CompatibilityVersion, Definitions: raw, ContentHash: hash}
	state.AIControl.RulesHash = hash
	state.Cities = []City{{ID: "own-city", OwnerID: "player-a", TileID: "home", Population: 2, StoredFood: 101, StoredProduction: 1, Queue: []ProductionItem{{ID: "settler-type", Kind: ProductionUnit, Cost: 1}}}}
	command := fixtureCommand()
	command.Type = CommandPass
	command.ID = "pass-a"
	waiting, _, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	command.ID = "pass-b"
	command.ActorPlayerID = "player-b"
	next, events, _, err := Apply(waiting, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].Population != 2 {
		t.Fatalf("scenario must collapse back to original population2: %+v", next.Cities[0])
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.Cities) != 2 {
		t.Fatalf("intermediate source chronology collapsed: %+v", batch)
	}
	if batch.Cities[0].Kind != AICityPopulationChanged || batch.Cities[0].PreviousPopulation != 2 || batch.Cities[0].Population != 1 || batch.Cities[1].PreviousPopulation != 1 || batch.Cities[1].Population != 2 || batch.Cities[1].Ordinal != 1 {
		t.Fatalf("actual production/food chronology=%+v", batch.Cities)
	}
}
func TestPlanningPreflightNeverPublishesAndResolutionKeepsEachAcceptedCityObservation(t *testing.T) {
	state := aiCityObservationFixture()
	state.Phase.Mode = "simultaneous"
	for index := range state.Players {
		state.Players[index].Controller = ControllerAI
	}
	other := state.Units[0]
	other.ID = "settler-b"
	other.OwnerID = "player-b"
	other.TileID = "foreign"
	state.Units = append(state.Units, other)
	command := aiFoundCityCommand()
	planned, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if events[0].AIObservations != nil {
		t.Fatal("preflight planning trial published facts before execution")
	}
	command.ID = "found-b"
	command.ActorPlayerID = "player-b"
	command.Payload = json.RawMessage(`{"unit_id":"settler-b","city_id":"city-b","name":"Other"}`)
	planned, events, _, err = Apply(planned, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if events[0].AIObservations != nil {
		t.Fatal("second planning trial leaked facts")
	}
	close := fixtureCommand()
	close.ID = "close-a"
	close.Type = CommandRoundComplete
	planned, _, _, err = Apply(planned, close, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	close.ID = "close-b"
	close.ActorPlayerID = "player-b"
	saved, err := CanonicalStateJSON(planned)
	if err != nil {
		t.Fatal(err)
	}
	restart, err := DecodeCanonicalStateJSON(saved)
	if err != nil {
		t.Fatal(err)
	}
	resolved, events, _, err := Apply(planned, close, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.Cities) != 2 {
		t.Fatalf("resolution clone lost prior accepted observations: %+v", batch)
	}
	if batch.Cities[0].PlayerID != "player-a" || batch.Cities[1].PlayerID != "player-b" || resolved.AIObservationTrace != nil {
		t.Fatalf("resolved observation ordering/cleanup=%+v", batch.Cities)
	}
	replay, replayEvents, _, err := Apply(restart, close, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	want, err := GameplayArtifactHash(resolved, events)
	if err != nil {
		t.Fatal(err)
	}
	got, err := GameplayArtifactHash(replay, replayEvents)
	if err != nil || got != want {
		t.Fatal("restart changed state/event/RNG observation artifacts")
	}
}
