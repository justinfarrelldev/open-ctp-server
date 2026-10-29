package engine

import (
	"testing"
)

func TestPrivateCityJournalDoesNotAlterOrdinaryMechanicsArtifacts(t *testing.T) {
	state := aiCityObservationFixture()
	legacy := state
	legacy.AIControl = nil
	next, events, _, err := Apply(state, aiFoundCityCommand(), state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	old, oldEvents, _, err := Apply(legacy, aiFoundCityCommand(), legacy.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	next.AIControl = nil
	events[0].AIObservations = nil
	want, err := GameplayArtifactHash(old, oldEvents)
	if err != nil {
		t.Fatal(err)
	}
	got, err := GameplayArtifactHash(next, events)
	if err != nil || got != want {
		t.Fatal("observation metadata changed ordinary state/event/RNG/ID behavior")
	}
}
func TestCallerTraceCannotInjectHistoryAndInternalTrialCopyIsOwned(t *testing.T) {
	state := aiCityObservationFixture()
	state.AIObservationTrace = &aiObservationTrace{cities: []AICityObservation{{CityID: "FORGED_CANARY"}}}
	command := fixtureCommand()
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil || events[0].AIObservations != nil || next.AIObservationTrace != nil {
		t.Fatal("caller-supplied transient history became authoritative")
	}
	owned := aiCityObservationFixture()
	recordAICityObservation(&owned, AICityCreated, City{ID: "genuine", OwnerID: "player-a", TileID: "home", Population: 1}, 0)
	copy, err := canonicalClone(owned)
	if err != nil {
		t.Fatal(err)
	}
	copyAIObservationTrace(&copy, owned)
	copy.AIObservationTrace.cities[0].CityID = "changed"
	if owned.AIObservationTrace.cities[0].CityID != "genuine" {
		t.Fatal("trial observation trace aliases prior accepted mechanics")
	}
}
func TestOwnedCityMissingLegacyGeometryIsExplicitNotDroppedOrInvented(t *testing.T) {
	state := aiCityObservationFixture()
	recordAICityObservation(&state, AICityLost, City{ID: "legacy", OwnerID: "player-a", TileID: "absent", Population: 3}, 3)
	batch := takeAIObservationBatch(&state)
	if batch == nil || len(batch.Cities) != 1 || batch.Cities[0].PositionKnown {
		t.Fatal("missing legacy own-city geometry silently dropped or became known coordinate0")
	}
}

func TestConflictingQueuedFoundingRejectsOnlyItsTrialHistory(t *testing.T) {
	state := aiCityObservationFixture()
	state.Phase.Mode = "simultaneous"
	for index := range state.Players {
		state.Players[index].Controller = ControllerAI
	}
	other := state.Units[0]
	other.ID = "settler-b"
	other.OwnerID = "player-b"
	state.Units = append(state.Units, other)
	command := aiFoundCityCommand()
	planned, _, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	command.ID = "competing-b"
	command.ActorPlayerID = "player-b"
	command.Payload = []byte(`{"unit_id":"settler-b","city_id":"competing-city","name":"Competing"}`)
	planned, _, _, err = Apply(planned, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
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
	_, events, _, err := Apply(planned, close, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.Cities) != 1 || batch.Cities[0].CityID != "own-city" {
		t.Fatalf("failed later trial polluted/dropped accepted history: %+v", batch)
	}
}
