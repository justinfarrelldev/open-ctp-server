package engine

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeExactMovementState(t *testing.T, configure ...func(*State, *rules.RuntimeRules)) (State, *rules.RuntimeRules) {
	t.Helper()
	return nativeExactHealthState(t, func(state *State, rt *rules.RuntimeRules) {
		raw, err := os.ReadFile(filepath.Join(os.Getenv("CTP_ORIGINAL_AI_INSTALLATION"), "ctp2_data/default/gamedata/Units.txt"))
		if err != nil {
			t.Fatal(err)
		}
		profiles, err := rules.CompileNativeUnitMovement(raw)
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]rules.RuntimeNativeUnitMovement{}
		for _, p := range profiles {
			byID[p.UnitID] = p
		}
		for n := range rt.Units {
			p := byID[rt.Units[n].ID]
			rt.Units[n].NativeMovement = &p
		}
		rt.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
		for _, apply := range configure {
			apply(state, rt)
		}
	})
}

func TestNativeUnitMovementActualBirthSingleDoubleAndRestart(t *testing.T) {
	state, _ := nativeExactMovementState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	unit := &state.Units[0]
	// Actual selected warrior MaxMovePoints100, not caller display fallback.
	if got, err := CurrentUnitMovement(*unit); err != nil || got != 100 {
		t.Fatal(got, err)
	}
	if err := SetNativeUnitMovement(unit, 2.25); err != nil {
		t.Fatal(err)
	}
	if unit.Movement != 2 {
		t.Fatal("display mirror grants fractional budget", unit.Movement)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CurrentUnitMovement(loaded.Units[0]); err != nil || got != 2.25 {
		t.Fatal(got, err)
	}
	copy, err := cloneOwnedState(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetNativeUnitMovement(&copy.Units[0], .5); err != nil {
		t.Fatal(err)
	}
	if loaded.Units[0].NativeMovement.Current != 2.25 {
		t.Fatal("mutable MP aliases canonical clone")
	}
	loaded.Units[0].NativeMovement = nil
	if _, err := CanonicalStateJSON(loaded); err == nil {
		t.Fatal("old omitted movement hydrated from integer")
	}
	before := unit.NativeMovement.Current
	for _, bad := range []float64{-1, math.NaN(), math.Inf(1), math.MaxFloat64} {
		if err := SetNativeUnitMovement(unit, bad); err == nil || unit.NativeMovement.Current != before {
			t.Fatal("invalid MP mutation", err)
		}
	}
}

func TestNativeUnitMovementStrictOptionalRootsAndOwnedJournal(t *testing.T) {
	state, _ := nativeExactMovementState(t)
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	if err := SetNativeUnitMovement(&state.Units[0], 2.25); err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{`"native_movement":{`, `"native_movement":null,"native_movement":{`}, {`"current":2.25`, `"current":null`}, {`"current":2.25`, `"current":2.25,"current":1`}, {`"units":[`, `"units":[],"units":[`}} {
		bad := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(raw, bad) {
			t.Fatal("test did not mutate MP", change)
		}
		if _, err := DecodeCanonicalStateJSON(bad); err == nil {
			t.Fatal("ambiguous exact movement accepted", change)
		}
	}
	for _, change := range [][2]string{{`"native_unit_movement_version":"ctp2-source-unit-movement-v1"`, `"native_unit_movement_version":null`}, {`"native_unit_movement_version":"ctp2-source-unit-movement-v1"`, `"Native_Unit_Movement_Version":"ctp2-source-unit-movement-v1"`}, {`"native_unit_movement_version":"ctp2-source-unit-movement-v1"`, `"native_unit_movement_version":"ctp2-source-unit-movement-v1","native_unit_movement_version":"ctp2-source-unit-movement-v1"`}, {`"native_movement":{`, `"native_movement":null,"native_movement":{`}} {
		bad := bytes.Replace(state.Rules.Definitions, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(bad, state.Rules.Definitions) {
			t.Fatal("test did not alter source selector", change)
		}
		sum := sha256.Sum256(bad)
		if _, err := rules.CompileRuntime(bad, fmt.Sprintf("%x", sum)); err == nil {
			t.Fatal("ambiguous movement rules accepted", change)
		}
	}
	fact := physicalUnitFact(state.Units[0])
	copied := cloneAIPhysicalUnits([]AIPhysicalUnitFact{fact})
	copied[0].NativeMovement.Current = 9
	if fact.NativeMovement.Current != 2.25 || state.Units[0].NativeMovement.Current != 2.25 {
		t.Fatal("journal mutable movement aliases")
	}
	state.Units[0].NativeMovement = nil
	if physicalUnitFact(state.Units[0]).NativeMovement != nil {
		t.Fatal("old fact acquired guessed MP")
	}
}
