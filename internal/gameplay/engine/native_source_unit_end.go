package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// UnitData::EndTurn. This shared callback does NOT advance a source frame,
// declare EndPlayer complete, reset movement, or drain Player::BeginTurn events.
// The canonical source-event handler must call it at the real end boundary.
func endNativeSourceUnits(ctx context.Context, state *State, actor string, runtime *rules.RuntimeRules) error {
	return endNativeSourceUnitsWithClone(ctx, state, actor, runtime, canonicalClone)
}

func endNativeSourceUnitsWithClone(ctx context.Context, state *State, actor string, runtime *rules.RuntimeRules, prepare func(State) (State, error)) error {
	if ctx == nil || state == nil || runtime == nil || runtime.ContentHash != state.Rules.ContentHash {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	if runtime.NativeUnitHealthVersion != NativeUnitHealthVersion {
		return ErrNativeUnitHealthUnavailable
	}
	cohort, err := SourceActorUnitRoster(*state, actor)
	if err != nil {
		return err
	}
	next, err := prepare(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	if err := endNativeSourceUnitCohort(ctx, &next, actor, runtime, cohort); err != nil {
		return err
	}
	*state = next
	return nil
}

// The enclosing trial owns rollback for the complete source-order cohort.
func endNativeSourceUnitCohort(ctx context.Context, state *State, actor string, runtime *rules.RuntimeRules, cohort []string) error {
	for _, id := range cohort {
		if err := ctx.Err(); err != nil {
			return err
		}
		unit, alive := unitByID(*state, id)
		if !alive {
			continue
		} // real earlier cargo death
		if unit.OwnerID != actor {
			return ErrNativePhysicalOrderUnknown
		}
		if err := endNativeSourceUnit(ctx, state, unit, runtime); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateState(*state); err != nil {
		return err
	}
	return nil
}
func sourceUnitPosition(state State, unit Unit) (Tile, error) {
	seen := map[string]bool{}
	for unit.TransportID != "" {
		if seen[unit.ID] {
			return Tile{}, ErrNativePhysicalOrderUnknown
		}
		seen[unit.ID] = true
		carrier, known := unitByID(state, unit.TransportID)
		if !known || carrier.OwnerID != unit.OwnerID {
			return Tile{}, ErrNativePhysicalOrderUnknown
		}
		unit = *carrier
	}
	if unit.InSpace {
		a, _ := armyByID(&state, unit.ArmyID)
		if !sourceOrbitalMember(state, unit, a) {
			return Tile{}, ErrNativeSourceTurnCallbacksUnavailable
		}
		unit.TileID = a.NativeBegin.LaunchTileID
	}
	tile, known := tileByID(state, unit.TileID)
	if !known {
		return Tile{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	return tile, nil
}
func sourceUnitEndFort(state State, runtime *rules.RuntimeRules, tile Tile) (bool, error) {
	for _, overlay := range state.Overlays {
		if overlay.TileID != tile.ID || overlay.Kind != "improvement" || overlay.Remaining != 0 {
			continue
		}
		effect, applicable, err := currentNativeImprovementEffect(runtime, overlay.ImprovementID, EffectiveTerrain(state, tile.ID))
		if err != nil {
			return false, err
		}
		if applicable && effect.DefenseBonus != 0 {
			return true, nil
		}
	}
	return false, nil
}
func endNativeSourceUnit(ctx context.Context, state *State, unit *Unit, runtime *rules.RuntimeRules) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := CurrentUnitHealth(*unit)
	if err != nil {
		return err
	}
	maximum, err := nativeUnitMaximumHealth(*state, *unit, runtime)
	if err != nil {
		return err
	}
	if current < maximum {
		if unit.FirstMove == nil {
			return ErrNativeUnitHealthUnavailable
		}
		if *unit.FirstMove {
			tile, err := sourceUnitPosition(*state, *unit)
			if err != nil {
				return err
			}
			fort, err := sourceUnitEndFort(*state, runtime, tile)
			if err != nil {
				return err
			}
			if fort {
				current = maximum
			} else {
				constants := runtime.NativeTurnConstants
				if constants == nil {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
				if err := rules.ValidateNativeTurnConstants(constants); err != nil {
					return err
				}
				rate := constants.NormalHealRate
				if _, city := cityByTile(*state, tile.ID); city {
					rate = constants.CityHealRate
				}
				healed := current + maximum*rate
				if math.IsNaN(healed) || math.IsInf(healed, 0) {
					return fmt.Errorf("native end-unit heal overflow")
				}
				current = min(maximum, healed)
			}
			if err := SetNativeUnitHealth(unit, current); err != nil {
				return err
			}
		}
	}
	if !hasEffect(unit.Effects, EffectNoFuelThenCrash) {
		return nil
	}
	if runtime.NativeNuclearAttack == nil {
		return ErrNativeNuclearAttackUnavailable
	}
	refuel, err := nativeUnitCanRefuel(*state, *unit, runtime)
	if err != nil {
		return err
	}
	if refuel {
		unit.Fuel = unit.MaxFuel
		return clearUnitMovement(unit)
	}
	if unit.InSpace {
		return nil
	}
	movement := float64(unit.Movement)
	if unit.NativeMovement != nil {
		var err error
		movement, err = CurrentUnitMovement(*unit)
		if err != nil {
			return err
		}
	}
	if movement < 0 || movement > math.MaxInt32 || unit.Fuel < 0 || unit.Fuel > math.MaxInt32 {
		return fmt.Errorf("native end-unit fuel inputs exceed source range")
	}
	remaining := int64(unit.Fuel) - int64(runtime.NativeNuclearAttack.NonSpaceFuelCost)*int64(movement/100)
	if remaining > 0 {
		unit.Fuel = int(remaining)
		return nil
	}
	// Physical removal alone cannot execute Unit::Kill's configured raw death
	// pollution/recursive owner callbacks. Missing source death history is not
	// known zero, for either controller. The ordinary source Kill kernel owns it.
	if !nativeMaterialEnabled(runtime) {
		return fmt.Errorf("source unit death callbacks unavailable: %w", ErrNativeEconomyUnavailable)
	}
	return removeUnitAndCargoContext(ctx, state, unit.ID, NativeUnitDeathOutOfFuel, "", runtime)
}
