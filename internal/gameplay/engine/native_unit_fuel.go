package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Pure UnitData::DeductMoveCost/CheckForRefuel arithmetic, shared by actual
// ordinary callbacks and authorized-current-facts budget guards. refuel is a
// derived physical eligibility fact, never an outcome supplied in a command.
func nativeUnitMoveBudget(unit Unit, moveCost, nonSpaceFuelCost int, refuel bool) (Unit, bool, error) {
	if err := deductUnitMovement(&unit, moveCost); err != nil {
		return Unit{}, false, err
	}
	consumeFirstMove(&unit)
	if !hasEffect(unit.Effects, EffectNoFuelThenCrash) {
		return unit, false, nil
	}
	remaining := int64(unit.Fuel) - int64(nonSpaceFuelCost)
	if remaining > 0 {
		unit.Fuel = int(remaining)
		return unit, false, nil
	}
	if refuel && unit.MaxFuel > 0 {
		unit.Fuel = unit.MaxFuel
		return unit, false, nil
	}
	if err := clearUnitMovement(&unit); err != nil {
		return Unit{}, false, err
	}
	unit.Fuel = 0
	return unit, true, nil
}

// Source UnitData.cpp5662 checks actual cargo, ANY existing city, or a completed
// airfield owned by the unit actor. Movement/occupation permission is guarded by
// its normal body BEFORE this post-step callback; this helper grants no access.
func nativeUnitCanRefuel(state State, unit Unit, runtime *rules.RuntimeRules) (bool, error) {
	if unit.TransportID != "" {
		return true, nil
	}
	if unit.TileID == "" || unit.InSpace {
		return false, nil
	}
	for _, city := range state.Cities {
		if city.TileID == unit.TileID {
			if runtime != nil && runtime.NativeUnitMovementVersion == NativeUnitMovementVersion && city.OwnerID != unit.OwnerID {
				continue // AI-039: selected shared refueling needs ordinary owner authority.
			}
			return true, nil
		}
	}
	for _, overlay := range state.Overlays {
		if overlay.TileID != unit.TileID || overlay.Kind != "improvement" || overlay.Remaining > 0 || overlay.OwnerID != unit.OwnerID {
			continue
		}
		effect, applicable, err := currentNativeImprovementEffect(runtime, overlay.ImprovementID, EffectiveTerrain(state, unit.TileID))
		if err != nil {
			return false, err
		}
		if applicable && containsString(effect.Flags, "Airport") {
			return true, nil
		}
	}
	return false, nil
}

// Actual ordinary mutation callback only; no RNG/IDs, controller exceptions,
// wallet or movement refill. Fuel crash follows the one normal removal pipeline.
func deductNativeUnitMoveCost(state *State, id string, moveCost, nonSpaceFuelCost int) (bool, error) {
	if state == nil {
		return false, fmt.Errorf("invalid native movement state")
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return false, err
	}
	return deductNativeUnitMoveCostWithRuntime(state, id, moveCost, nonSpaceFuelCost, runtime)
}

func deductNativeUnitMoveCostWithRuntime(state *State, id string, moveCost, nonSpaceFuelCost int, runtime *rules.RuntimeRules) (bool, error) {
	if state == nil || moveCost < 0 || nonSpaceFuelCost < 0 {
		return false, fmt.Errorf("invalid native movement/fuel cost")
	}
	if _, err := nativePhysicalMutationEnabled(state); err != nil {
		return false, err
	}
	unit, known := unitByID(*state, id)
	if !known {
		return false, fmt.Errorf("actual native fuel actor unavailable")
	}
	refuel := false
	if hasEffect(unit.Effects, EffectNoFuelThenCrash) && unit.Fuel <= nonSpaceFuelCost {
		var err error
		refuel, err = nativeUnitCanRefuel(*state, *unit, runtime)
		if err != nil {
			return false, err
		}
	}
	after, crashed, err := nativeUnitMoveBudget(*unit, moveCost, nonSpaceFuelCost, refuel)
	if err != nil {
		return false, err
	}
	unit.Movement, unit.Fuel, unit.FirstMove = after.Movement, after.Fuel, after.FirstMove
	unit.NativeMovement = after.NativeMovement
	if crashed {
		removeUnitAndCargo(state, id)
		if state.NativePhysicalOrderError != nil {
			return false, state.NativePhysicalOrderError
		}
	}
	return crashed, nil
}
