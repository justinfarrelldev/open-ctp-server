package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func physicalBodyFixture(t *testing.T) State {
	t.Helper()
	state := ordinaryBodyFixture()
	state.Tiles = []Tile{{ID: "home", Terrain: TerrainPlains, Open: true}}
	state.Units = []Unit{{ID: "actor", OwnerID: "player-a", TileID: "home", Domain: DomainLand, Movement: 1, MaxMovement: 1, Health: 1, MaxHealth: 1}}
	var err error
	state, err = InitializeAIOrdinaryBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = InitializeAIPhysicalBodyHistory(state)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
func TestAIPhysicalBodyHistoryRecordsOnlyActualTypedOwnBodyAndNotIgnoredFields(t *testing.T) {
	state := physicalBodyFixture(t)
	command := fixtureCommand()
	command.Type = CommandSleep
	command.Payload = []byte(`{"unit_id":"actor","ignored":"PRIVATE_CALLER_CANARY","foreign_stats":{"secret":9000}}`)
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].AIObservations == nil || events[0].AIObservations.PhysicalBodySchema != AIPhysicalBodyObservationVersion || len(events[0].AIObservations.PhysicalBodies) != 1 {
		t.Fatal("actual physical body not journalled", events)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	if fact.CommandID != command.ID || fact.CommandType != command.Type || fact.PlayerID != command.ActorPlayerID || fact.EventType != "unit.slept" || fact.Turn != 1 || len(fact.OwnBefore) != 1 || len(fact.OwnAfter) != 1 || !fact.OwnAfter[0].Asleep || fact.OwnBefore[0].Asleep || len(fact.RemovedOwnUnitIDs) != 0 {
		t.Fatal("incorrect actual owned body proof", fact)
	}
	raw, _ := json.Marshal(fact)
	if bytes.Contains(raw, []byte("CANARY")) || bytes.Contains(raw, []byte("foreign_stats")) {
		t.Fatal("raw caller/foreign body crossed closed journal")
	}
	if !reflect.DeepEqual(state.RNG, next.RNG) || next.Revision != state.Revision+1 || next.EventSequence != state.EventSequence+1 {
		t.Fatal("journal created extra RNG/sequence")
	}
	if err := ValidateAIPhysicalBodyObservation(fact, command.ActorPlayerID, 1); err != nil {
		t.Fatal(err)
	}
	raw, _ = CanonicalStateJSON(next)
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil || restored.AIControl.PhysicalBodyHistoryVersion != AIPhysicalBodyObservationVersion {
		t.Fatal("physical history profile restart changed", err)
	}
}
func TestAIPhysicalBodyHistoryActualRemovalNotCurrentAbsenceAndRejectionHasNoBody(t *testing.T) {
	state := physicalBodyFixture(t)
	command := fixtureCommand()
	command.Type = CommandDisband
	command.Payload = []byte(`{"unit_id":"actor"}`)
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	if len(next.Units) != 0 || !reflect.DeepEqual(fact.RemovedOwnUnitIDs, []string{"actor"}) || len(fact.OwnAfter) != 0 {
		t.Fatal("actual removal not instrumented", fact)
	}
	command.ID = "missing-already"
	if _, events, _, err := Apply(next, command, state.Rules, fixtureSources()); err == nil || events != nil {
		t.Fatal("snapshot absence/rejection emitted physical success")
	}
}
func TestAIPhysicalBodyHistoryQueuedProposalHasNoBody(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		state := physicalBodyFixture(t)
		state.Phase.Mode = mode
		command := fixtureCommand()
		command.Type = CommandSleep
		command.Payload = []byte(`{"unit_id":"actor"}`)
		next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			if event.AIObservations != nil && len(event.AIObservations.PhysicalBodies) > 0 {
				t.Fatal("queued proposal was actual body evidence")
			}
		}
		if next.Units[0].Asleep {
			t.Fatal("planning physically executed sleep")
		}
	}
}

func TestAIPhysicalBodyRandomFailedAcceptedEffectIsAttemptNotGoalSuccess(t *testing.T) {
	state := task11State()
	for i := range state.Players {
		if state.Players[i].ID == "player-a" {
			state.Players[i].Controller = ControllerAI
		}
	}
	state.Units[0].Effects = []Effect{{Kind: EffectSpecialConvertCity, Value: 10}}
	legacy := state
	legacy.AIControl = nil
	control := physicalBodyFixture(t).AIControl
	state.AIControl = control
	state.AIControl.RulesHash = state.Rules.ContentHash
	command := fixtureCommand()
	command.Type = CommandConvertCity
	command.Payload = []byte(`{"unit_id":"agent","city_id":"target-city"}`)
	next, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	ordinary, oldEvents, _, err := Apply(legacy, command, legacy.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	if events[0].Type != EventCityConversionFailed || events[0].AIObservations == nil || len(events[0].AIObservations.PhysicalBodies) != 1 {
		t.Fatal("actual failed accepted effect lost/turned into success", events, state.Players, state.AIControl, command.ActorPlayerID)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	if fact.EventType != EventCityConversionFailed || fact.OwnAfter[0].Movement != 3 || next.Cities[0].ConvertedToPlayerID != "" {
		t.Fatal("journal relabelled accepted attempt as objective", fact)
	}
	if !reflect.DeepEqual(next.Units, ordinary.Units) || !reflect.DeepEqual(next.Cities, ordinary.Cities) || !reflect.DeepEqual(next.RNG, ordinary.RNG) || events[0].ID != oldEvents[0].ID {
		t.Fatal("journal altered ordinary effect/resource/RNG/ID sequence")
	}
}

func TestAIPhysicalBodyHistoryActualGroupAndBothTransportReferences(t *testing.T) {
	for _, kind := range []string{CommandArmyCreate, CommandEmbark} {
		t.Run(kind, func(t *testing.T) {
			state := physicalBodyFixture(t)
			other := state.Units[0]
			other.ID = "other"
			state.Units[0].CargoCapacity = 2
			state.Units[0].CargoDomains = []string{DomainLand}
			state.Units = append(state.Units, other)
			command := fixtureCommand()
			command.Type = kind
			command.Payload = []byte(`{"army_id":"actual-group","unit_ids":["actor","other"]}`)
			if kind == CommandEmbark {
				command.Payload = []byte(`{"unit_id":"other","transport_id":"actor"}`)
			}
			_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			fact := events[0].AIObservations.PhysicalBodies[0]
			if len(fact.OwnBefore) != 2 || len(fact.OwnAfter) != 2 {
				t.Fatal("actual second physical subject missing", fact)
			}
			for _, unit := range fact.OwnAfter {
				if kind == CommandArmyCreate && unit.ArmyID != "actual-group" {
					t.Fatal("actual group postcondition missing", fact)
				}
				if kind == CommandEmbark && unit.UnitID == "other" && unit.TransportID != "actor" {
					t.Fatal("actual transport postcondition missing", fact)
				}
			}
		})
	}
}
