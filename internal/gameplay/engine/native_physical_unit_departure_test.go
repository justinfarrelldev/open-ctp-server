package engine

import (
	"reflect"
	"testing"
)

func TestNativePhysicalUnitDepartureRetainsPoolAndArmyUntilAfterReverseCargo(t *testing.T) {
	state := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &state, "carrier", "player-a", "t0", 2)
	appendPhysicalUnit(t, &state, "a-cargo", "player-a", "t0", 0)
	appendPhysicalUnit(t, &state, "z-cargo", "player-a", "t0", 0)
	transport, _ := unitByID(state, "carrier")
	transport.CargoDomains = []string{DomainLand}
	for _, id := range []string{"a-cargo", "z-cargo"} {
		if err := embark(&state, "player-a", embarkPayload{UnitID: id, TransportID: "carrier"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := InitializeNativeLifecycleJournal(&state, "player-a"); err != nil {
		t.Fatal(err)
	}
	carrier, _ := unitByID(state, "carrier")
	armyID := carrier.ArmyID
	rootDeparture, err := nativePhysicalUnitDeparting(&state, "carrier")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := unitByID(state, "carrier"); !ok {
		t.Fatal("root pool erased before cargo")
	}
	if army, ok := armyByID(&state, armyID); !ok || !reflect.DeepEqual(army.UnitIDs, []string{"carrier"}) {
		t.Fatal("root army removed before cargo callbacks")
	}
	row, _ := physicalActorRow(state.NativePhysicalOrder, "player-a")
	if !reflect.DeepEqual(state.NativePhysicalOrder.Actors[row].UnitIDs, []string{"a-cargo", "z-cargo"}) {
		t.Fatal("root owner refs not removed before cargo")
	}
	if _, err := SourceActorUnitRoster(state, "player-a"); err == nil {
		t.Fatal("public getter accepted incomplete in-flight state")
	}
	if err := nativePhysicalUnitDepartureFinished(&state, rootDeparture); err == nil {
		t.Fatal("root finalized with live cargo")
	}
	clone := cloneStateForNormalization(state)
	if err := nativePhysicalUnitDepartureFinished(&clone, rootDeparture); err == nil {
		t.Fatal("departure bound to another trial")
	}
	for _, id := range []string{"z-cargo", "a-cargo"} {
		childDeparture, err := nativePhysicalUnitDeparting(&state, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := nativePhysicalUnitDepartureFinished(&state, childDeparture); err != nil {
			t.Fatal(err)
		}
		if err := nativePhysicalUnitDepartureFinished(&state, childDeparture); err == nil {
			t.Fatal("duplicate child finalization accepted")
		}
		for n := range state.Units {
			if state.Units[n].ID == id {
				state.Units = append(state.Units[:n], state.Units[n+1:]...)
				break
			}
		}
	}
	if err := nativePhysicalUnitDepartureFinished(&state, rootDeparture); err != nil {
		t.Fatal(err)
	}
	if err := nativePhysicalUnitDepartureFinished(&state, rootDeparture); err == nil {
		t.Fatal("duplicate root finalization accepted")
	}
	leaveUnitArmy(&state, "carrier")
	state.Units = nil
	if err := ValidateState(state); err != nil {
		t.Fatal(err)
	}
	facts := state.AIObservationTrace.lifecycle
	if len(facts) != 3 || facts[0].OwnBefore[0].UnitID != "carrier" || facts[1].OwnBefore[0].UnitID != "z-cargo" || facts[2].OwnBefore[0].UnitID != "a-cargo" {
		t.Fatal("source root then reverse-cargo journal", facts)
	}
	for _, fact := range facts {
		if fact.Kind != "unit-removed" {
			t.Fatal("fake living-unit ungroup after departure", fact)
		}
	}
}

func TestNativePhysicalUnitDepartureRejectsChangedSourceTypeBeforeFinalization(t *testing.T) {
	state := nativeArmyRosterFixture(t)
	appendPhysicalUnit(t, &state, "unit", "player-a", "t0", 0)
	departure, err := nativePhysicalUnitDeparting(&state, "unit")
	if err != nil {
		t.Fatal(err)
	}
	unit, _ := unitByID(state, "unit")
	unit.TypeID = "changed-after-departure"
	if err := nativePhysicalUnitDepartureFinished(&state, departure); err == nil {
		t.Fatal("changed source type admitted to original departure")
	}
}
