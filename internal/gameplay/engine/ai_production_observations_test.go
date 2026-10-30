package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func aiQueueObservationFixture() State {
	s := aiCityObservationFixture()
	s.Cities = []City{{ID: "own-city", OwnerID: "player-a", TileID: "home", Population: 1, Happiness: 100}}
	return s
}
func aiObservedQueueCommand() Command {
	command := fixtureCommand()
	command.Type = CommandQueueProduction
	command.Payload = json.RawMessage(`{"city_id":"own-city","item":{"id":"warrior","kind":"unit","cost":7}}`)
	return command
}

// Governor::FillEmptyBuildQueues decrements demand only after actual accepted
// insertion. A proposal or later collapsed queue snapshot is not that receipt.
func TestAcceptedAIProductionInsertionRecordsActualQueueIdentityAndParentCommand(t *testing.T) {
	state := aiQueueObservationFixture()
	command := aiObservedQueueCommand()
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].AIObservations == nil {
		t.Fatal("accepted queue omitted durable private insertion evidence")
	}
	batch := events[0].AIObservations
	if batch.ProductionSchema != AIProductionObservationVersion || len(batch.Production) != 1 {
		t.Fatalf("production family version/count %+v", batch)
	}
	fact := batch.Production[0]
	if fact.Ordinal != 0 || fact.PlayerID != "player-a" || fact.CityID != "own-city" || fact.CommandID != command.ID || fact.EntryID != next.Cities[0].Queue[0].EntryID || fact.ItemID != "warrior" || fact.ItemKind != ProductionUnit || fact.Cost != 7 || fact.Position != 0 || fact.Turn != state.Phase.Turn {
		t.Fatalf("private accepted queue fact differs from actual mechanics %+v", fact)
	}
	if len(state.Cities[0].Queue) != 0 || state.AIObservationTrace != nil || next.AIObservationTrace != nil || !reflect.DeepEqual(state.RNG, next.RNG) {
		t.Fatal("private evidence mutated caller/retained trace/consumed RNG")
	}
	raw, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	var restored []Event
	if err := json.Unmarshal(raw, &restored); err != nil || !reflect.DeepEqual(batch, restored[0].AIObservations) {
		t.Fatal("accepted production receipt not JSONB/restart-safe", err)
	}
	var wire struct {
		AI struct {
			Cities []json.RawMessage `json:"cities"`
		} `json:"ai_observations"`
	}
	eventRaw, _ := json.Marshal(events[0])
	if err := json.Unmarshal(eventRaw, &wire); err != nil || wire.AI.Cities == nil {
		t.Fatal("new family poisoned existing city-history empty-array contract")
	}
}
func TestProductionEvidenceOmitsLegacyHumanRejectedAndPlanningOnlyInputs(t *testing.T) {
	for _, mode := range []string{"legacy", "human", "rejected"} {
		s := aiQueueObservationFixture()
		command := aiObservedQueueCommand()
		switch mode {
		case "legacy":
			s.AIControl = nil
		case "human":
			for i := range s.Players {
				if s.Players[i].ID == "player-a" {
					s.Players[i].Controller = ControllerHuman
				}
			}
		case "rejected":
			command.Payload = json.RawMessage(`{"city_id":"missing","item":{"id":"warrior","kind":"unit","cost":7}}`)
		}
		_, events, _, err := Apply(s, command, s.Rules, fixtureSources())
		if mode == "rejected" {
			if err == nil || events != nil {
				t.Fatal("rejected queue committed private insertion")
			}
		} else if err != nil || events[0].AIObservations != nil {
			t.Fatal("legacy/human queue acquired native private evidence", err)
		}
		if s.AIObservationTrace != nil {
			t.Fatal("rejected or legacy trial retained insertion evidence")
		}
	}
}
func TestQueuedProductionEvidenceWaitsForMechanicsAndExcludesRejectedLaterTrial(t *testing.T) {
	state := aiQueueObservationFixture()
	state.Phase.Mode = "simultaneous"
	for i := range state.Players {
		state.Players[i].Controller = ControllerAI
	}
	for i := 0; i < MaxProductionQueueEntries+1; i++ {
		command := aiObservedQueueCommand()
		command.ID = fmt.Sprintf("queued-production-%d", i)
		next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		if events[0].AIObservations != nil {
			t.Fatal("planning acceptance fabricated physical queue insertion")
		}
		state = next
	}
	close := fixtureCommand()
	close.ID = "production-close-a"
	close.Type = CommandRoundComplete
	state, _, _, err := Apply(state, close, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	close.ID = "production-close-b"
	close.ActorPlayerID = "player-b"
	_, events, _, err := Apply(state, close, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	batch := events[0].AIObservations
	if batch == nil || len(batch.Production) != MaxProductionQueueEntries {
		t.Fatalf("failed queued capacity trial corrupted accepted facts %+v", batch)
	}
	for i, fact := range batch.Production {
		if fact.Ordinal != i || fact.CommandID != fmt.Sprintf("queued-production-%d", i) || fact.EntryID == "" {
			t.Fatal("queued original command identity/order lost at parent round event")
		}
	}
}
func TestAIProductionTraceClonesAndDoesNotEraseLaterKnownCityCoordinates(t *testing.T) {
	s := aiQueueObservationFixture()
	command := aiObservedQueueCommand()
	next, events, _, err := Apply(s, command, s.Rules, fixtureSources())
	if err != nil || events[0].AIObservations == nil {
		t.Fatal("production evidence unavailable", err)
	}
	fact := events[0].AIObservations.Production[0]
	next.AIObservationTrace = &aiObservationTrace{production: []AIProductionObservation{fact}}
	copy := next
	copyAIObservationTrace(&copy, next)
	copy.AIObservationTrace.production[0].CityID = "changed"
	if next.AIObservationTrace.production[0].CityID != "own-city" {
		t.Fatal("trial production trace aliases caller")
	}
	recordAICityObservation(&next, AICityPopulationChanged, next.Cities[0], 0)
	batch := takeAIObservationBatch(&next)
	if len(batch.Cities) != 1 || !batch.Cities[0].PositionKnown || batch.Cities[0].X != 0 || batch.Cities[0].Y != 0 {
		t.Fatal("production-first lazy trace lost genuine current city geometry")
	}
}
