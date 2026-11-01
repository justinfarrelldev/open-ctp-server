package engine

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

// Source CheckForRefuel reads m_pos even for a space unit. The current legacy
// orbital schema does not retain that raw position; it cannot certify no city.
func TestNativeUnitResetSpaceFuelWithoutRawPositionIsUnknown(t *testing.T) {
	state, _ := nativeExactMovementState(t, func(_ *State, rt *rules.RuntimeRules) { rt.NativeUnitResetVersion = rules.NativeUnitResetVersion })
	appendNativeHealthUnit(t, &state, "unit", "player-a", state.Tiles[0].ID)
	unit := state.Units[0]
	unit.InSpace = true
	unit.TileID = ""
	unit.Fuel = 300
	unit.MaxFuel = 300
	unit.Effects = append(unit.Effects, Effect{Kind: EffectNoFuelThenCrash})
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resetNativeSourceUnit(context.Background(), &state, &unit, rt); !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
		t.Fatal("missing raw space position certified a refuel outcome", err)
	}
}
