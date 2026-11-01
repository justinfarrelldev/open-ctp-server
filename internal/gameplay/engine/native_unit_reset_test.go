package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"testing"
)

func TestNativeUnitResetActualBirthFlagsChronologyAndRestart(t *testing.T) {
	state, _ := nativeExactMovementState(t, func(_ *State, rt *rules.RuntimeRules) { rt.NativeUnitResetVersion = rules.NativeUnitResetVersion })
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	unit := &state.Units[0]
	if unit.NativeMovement.ResetFlags == nil || unit.NativeMovement.ResetFlags.Version != rules.NativeUnitResetVersion {
		t.Fatal("missing genuine constructor flags")
	}
	unit.NativeMovement.ResetFlags.Entrenching = true
	unit.NativeMovement.ResetFlags.PerformedSpaceTransition = true
	if err := SetNativeUnitMovement(unit, .25); err != nil {
		t.Fatal(err)
	}
	beforeRNG := state.RetailRNG
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
		t.Fatal(err)
	}
	unit = &state.Units[0]
	if unit.NativeMovement.Current != 100 || !unit.Fortified || unit.NativeMovement.ResetFlags.Entrenching || unit.NativeMovement.ResetFlags.PerformedSpaceTransition || unit.FirstMove == nil || !*unit.FirstMove {
		t.Fatal("source reset chronology", unit)
	}
	if !reflect.DeepEqual(state.RetailRNG, beforeRNG) {
		t.Fatal("reset consumed RNG")
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	clone := cloneStateForNormalization(loaded)
	clone.Units[0].NativeMovement.ResetFlags.Entrenching = true
	if loaded.Units[0].NativeMovement.ResetFlags.Entrenching {
		t.Fatal("reset flags alias trial")
	}
	for _, change := range [][2]string{{`"reset_flags":{`, `"reset_flags":null,"reset_flags":{`}, {`"entrenching":false`, `"entrenching":false,"entrenching":true`}} {
		forged := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(forged, raw) {
			t.Fatal("fixture did not alter flags")
		}
		if _, err := DecodeCanonicalStateJSON(forged); err == nil {
			t.Fatal("ambiguous reset flags admitted")
		}
	}
	unit.NativeMovement.ResetFlags = nil
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err == nil {
		t.Fatal("missing flag history hydrated")
	}
}

// UnitData::Entrench marks IS_ENTRENCHING, not IS_ENTRENCHED. Reset promotes
// only after an unmoved turn; no immediate free defense is granted.
func TestNativeUnitResetOrdinaryEntrenchUsesDeferredSourceFlag(t *testing.T) {
	state, _ := nativeExactMovementState(t, func(_ *State, rt *rules.RuntimeRules) { rt.NativeUnitResetVersion = rules.NativeUnitResetVersion })
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(unitPayload{UnitID: "unit"})
	if _, err := applyUnitCommandContext(context.Background(), &state, Command{Type: CommandFortify, ActorPlayerID: "player-a", Payload: payload}, rt); err != nil {
		t.Fatal(err)
	}
	if state.Units[0].Fortified || !state.Units[0].NativeMovement.ResetFlags.Entrenching {
		t.Fatal("ordinary source fortify granted immediate entrenchment")
	}
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
		t.Fatal(err)
	}
	if !state.Units[0].Fortified || state.Units[0].NativeMovement.ResetFlags.Entrenching {
		t.Fatal("actual source reset did not complete entrenchment")
	}
}

func TestNativeUnitResetUnknownCancellationAndSpentEntrenchment(t *testing.T) {
	state, _ := nativeExactMovementState(t, func(_ *State, rt *rules.RuntimeRules) { rt.NativeUnitResetVersion = rules.NativeUnitResetVersion })
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	first := false
	state.Units[0].FirstMove = &first
	state.Units[0].NativeMovement.ResetFlags.Entrenching = true
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{nil, func() context.Context { c, cancel := context.WithCancel(context.Background()); cancel(); return c }()} {
		before, _ := CanonicalStateJSON(state)
		if err := resetNativeSourceUnits(ctx, &state, "player-a", rt); err == nil {
			t.Fatal("missing/canceled context admitted")
		}
		after, _ := CanonicalStateJSON(state)
		if !bytes.Equal(before, after) {
			t.Fatal("failed reset published")
		}
	}
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err != nil {
		t.Fatal(err)
	}
	if state.Units[0].Fortified || !state.Units[0].NativeMovement.ResetFlags.Entrenching || !*state.Units[0].FirstMove {
		t.Fatal("spent FIRST_MOVE completed entrenchment")
	}
	state.NativeSourcePreflight = true
	if err := resetNativeSourceUnits(context.Background(), &state, "player-a", rt); err == nil {
		t.Fatal("preflight gained reset authority")
	}
}
