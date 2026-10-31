package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestAIPhysicalBodyProfileExplicitFreshClosedAndLegacyOmitted(t *testing.T) {
	legacy := ordinaryBodyFixture()
	raw, _ := CanonicalStateJSON(legacy)
	if bytes.Contains(raw, []byte("physical_body_history")) {
		t.Fatal("legacy physical profile migrated")
	}
	if _, err := InitializeAIPhysicalBodyHistory(legacy); err == nil {
		t.Fatal("physical history without strict existing evidence baseline")
	}
	state := physicalBodyFixture(t)
	for _, change := range []func(*State){func(s *State) { s.Revision = 1 }, func(s *State) { s.EventSequence = 1 }, func(s *State) { s.Phase.Turn = 2 }, func(s *State) { s.AIControl.PhysicalBodyHistoryVersion = "future" }} {
		candidate := state
		candidate.AIControl = &AIControlState{}
		*candidate.AIControl = *state.AIControl
		candidate.AIControl.PhysicalBodyHistoryVersion = ""
		change(&candidate)
		if _, err := InitializeAIPhysicalBodyHistory(candidate); err == nil {
			t.Fatal("physical baseline recreated after historical boundary")
		}
	}
	raw, _ = CanonicalStateJSON(state)
	marker := []byte(`"physical_body_history_version":"` + AIPhysicalBodyObservationVersion + `"`)
	for _, replacement := range []string{`"physical_body_history_version":null`, `"physical_body_history_version":"future"`, string(marker) + `,"physical_body_history_version":"` + AIPhysicalBodyObservationVersion + `"`} {
		bad := bytes.Replace(raw, marker, []byte(replacement), 1)
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("invalid/duplicate physical profile admitted")
		}
	}
}
func TestAIPhysicalBodyTraceOwnsAllNestedFactsAndDoesNotInferRemoval(t *testing.T) {
	state := physicalBodyFixture(t)
	first := true
	state.Units[0].FirstMove = &first
	command := fixtureCommand()
	command.Type = CommandSleep
	command.Payload = []byte(`{"unit_id":"actor"}`)
	state.AIObservationTrace = &aiObservationTrace{physicalBodies: []AIPhysicalBodyObservation{{CommandID: "FORGED_CALLER_PROOF"}}}
	_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	if fact.CommandID == "FORGED_CALLER_PROOF" || len(events[0].AIObservations.PhysicalBodies) != 1 {
		t.Fatal("caller physical trace laundered")
	}
	copy := cloneAIPhysicalBodies([]AIPhysicalBodyObservation{fact})
	copy[0].OwnBefore[0].FirstMove = new(bool)
	copy[0].CommandPayload[0] = 'x'
	if !*fact.OwnBefore[0].FirstMove || !json.Valid(fact.CommandPayload) {
		t.Fatal("nested physical facts alias caller")
	}
	// A transfer is not a deletion from the unit registry. Mere post-frame absence
	// must never fabricate a consumed/dead member fact.
	changed := fact
	changed.OwnAfter = []AIPhysicalUnitFact{}
	changed.RemovedOwnUnitIDs = nil
	if err := ValidateAIPhysicalBodyObservation(changed, fact.PlayerID, fact.Turn); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fact.RemovedOwnUnitIDs, changed.RemovedOwnUnitIDs) {
		t.Fatal("post-frame absence inferred removal")
	}
}
func TestAIPhysicalBodySemanticRequestAdmitsJSONBOrderingButRejectsExtraFields(t *testing.T) {
	state := physicalBodyFixture(t)
	command := fixtureCommand()
	command.Type = CommandSleep
	command.Payload = []byte(`{"unit_id":"actor"}`)
	_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	fact := events[0].AIObservations.PhysicalBodies[0]
	fact.CommandPayload = []byte(`{ "unit_id" : "actor" }`)
	if err := ValidateAIPhysicalBodyObservation(fact, fact.PlayerID, 1); err != nil {
		t.Fatal("JSONB formatting rejected actual semantic request", err)
	}
	fact.CommandPayload = []byte(`{"unit_id":"actor","extra":"HIDDEN_CANARY"}`)
	if err := ValidateAIPhysicalBodyObservation(fact, fact.PlayerID, 1); err == nil {
		t.Fatal("raw ignored fields in closed physical journal")
	}
}

func TestAIPhysicalBodyClosedOwnReferenceFramesBindActualActor(t *testing.T) {
	state := physicalBodyFixture(t)
	command := fixtureCommand()
	command.Type = CommandSleep
	command.Payload = []byte(`{"unit_id":"actor"}`)
	_, events, _, err := Apply(state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	actual := events[0].AIObservations.PhysicalBodies[0]
	for _, kind := range []string{"missing-actor", "substituted-actor", "removed-still-present"} {
		t.Run(kind, func(t *testing.T) {
			fact := cloneAIPhysicalBodies([]AIPhysicalBodyObservation{actual})[0]
			switch kind {
			case "missing-actor":
				fact.OwnBefore = nil
				fact.OwnAfter = nil
			case "substituted-actor":
				fact.OwnBefore[0].UnitID = "different"
				fact.OwnAfter = nil
			case "removed-still-present":
				fact.RemovedOwnUnitIDs = []string{"actor"}
			}
			if err := ValidateAIPhysicalBodyObservation(fact, fact.PlayerID, 1); err == nil {
				t.Fatal("unbound/contradictory actual body frames admitted")
			}
		})
	}
}

func TestAIPhysicalBodyRequestNormalizesOnlyActuallyUsedFamilyFields(t *testing.T) {
	for _, kind := range []string{CommandConvertCity, CommandSoothsaying, CommandPlantNuke} {
		raw, _, err := NormalizePhysicalCommandRequest(kind, []byte(`{"unit_id":"actor","city_id":"target","advance_id":"IGNORED_TECH_CANARY","target_unit_id":"IGNORED_UNIT_CANARY"}`))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("CANARY")) {
			t.Fatal("unused cross-family typed fields entered physical evidence", kind, string(raw))
		}
	}
	raw, _, err := NormalizePhysicalCommandRequest(CommandSue, []byte(`{"unit_id":"actor","target_unit_id":"defendant","city_id":"IGNORED_CITY_CANARY","advance_id":"IGNORED_TECH_CANARY"}`))
	if err != nil || bytes.Contains(raw, []byte("CANARY")) {
		t.Fatal("unit-Sue borrowed ignored city/technology fields", string(raw), err)
	}
}
