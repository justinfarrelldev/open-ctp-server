package engine

import (
	"context"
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
	fuel, survived := SourceFuelAfterStep(unit.Fuel, unit.MaxFuel, nonSpaceFuelCost, refuel)
	unit.Fuel = fuel
	if !survived {
		if err := clearUnitMovement(&unit); err != nil {
			return Unit{}, false, err
		}
	}
	return unit, !survived, nil
}

// SourceFuelAfterStep is the pure post-step debit for fuel-crash units. It
// grants neither movement nor authority to use the proposed refuel facility.
func SourceFuelAfterStep(fuel, capacity, cost int, refuel bool) (int, bool) {
	if fuel > cost {
		return fuel - cost, true
	}
	if refuel && capacity > 0 {
		return capacity, true
	}
	return 0, false
}

// Source UnitData.cpp5662 checks actual cargo, ANY existing city, or a completed
// airfield owned by the unit actor. Movement/occupation permission is guarded by
// its normal body BEFORE this post-step callback; this helper grants no access.
func nativeUnitCanRefuel(state State, unit Unit, runtime *rules.RuntimeRules) (bool, error) {
	if unit.TransportID != "" {
		return true, nil
	}
	if unit.InSpace && knownSourceOrbit(state, unit) {
		a, _ := armyByID(&state, unit.ArmyID)
		unit.TileID = a.NativeBegin.LaunchTileID
		unit.InSpace = false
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
		refuel, err := nativeAirportCanRefuel(overlay, EffectiveTerrain(state, unit.TileID), runtime)
		if err != nil {
			return false, err
		}
		if refuel {
			return true, nil
		}
	}
	return false, nil
}

func nativeAirportCanRefuel(overlay TileOverlay, terrain string, runtime *rules.RuntimeRules) (bool, error) {
	effect, applicable, err := currentNativeImprovementEffect(runtime, overlay.ImprovementID, terrain)
	return applicable && containsString(effect.Flags, "Airport"), err
}

// ObservedSourceRefuel reports facilities on cells already admitted by the
// viewer's movement sight. A missing current effect is unknown, not no airport.
func (i *Inspector) ObservedSourceRefuel(ctx context.Context, actor string, visible map[string]bool) (ready, unknown map[string]bool, err error) {
	if ctx == nil {
		return nil, nil, fmt.Errorf("observed refuel requires context")
	}
	if i == nil || i.runtime == nil || i.runtime.NativeNuclearAttack == nil {
		return nil, nil, ctx.Err()
	}
	ready, unknown = make(map[string]bool), make(map[string]bool)
	for _, city := range i.state.Cities {
		if visible[city.TileID] && (city.OwnerID == actor || i.runtime.NativeUnitMovementVersion != NativeUnitMovementVersion) {
			ready[city.TileID] = true
		}
	}
	for n, overlay := range i.state.Overlays {
		if n%256 == 0 && ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if !visible[overlay.TileID] || overlay.OwnerID != actor || overlay.Kind != "improvement" || overlay.Remaining > 0 {
			continue
		}
		refuel, err := nativeAirportCanRefuel(overlay, i.EffectiveTerrain(overlay.TileID), i.runtime)
		if err != nil {
			unknown[overlay.TileID] = true
		} else if refuel {
			ready[overlay.TileID] = true
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return ready, unknown, nil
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
