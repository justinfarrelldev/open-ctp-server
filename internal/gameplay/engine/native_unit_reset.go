package engine

import (
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// These are actual UnitData flags in the existing exact movement namespace.
// Fortified and FirstMove remain the sole entrenched/FIRST_MOVE fields. Missing
// old flags are unknown; only the genuine constructor can establish false.
type NativeUnitResetFlags struct {
	Begin                    *NativeUnitBeginFlags `json:"begin,omitempty"`
	Version                  string                `json:"version"`
	Entrenching              bool                  `json:"entrenching"`
	PerformedSpaceTransition bool                  `json:"performed_space_transition"`
}

// Auxiliary UnitData flags; existing UsedActiveDefense/ActionState and
// PerformedSpaceTransition remain their sole canonical fields.
type NativeUnitBeginFlags struct {
	Version            string `json:"version"`
	UsedSpecialJustNow bool   `json:"used_special_just_now"`
	TurnOver           bool   `json:"turn_over"`
}

func (p *NativeUnitBeginFlags) UnmarshalJSON(raw []byte) error {
	type plain NativeUnitBeginFlags
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Version != rules.NativeUnitBeginVersion {
		return ErrNativeUnitMovementUnavailable
	}
	*p = NativeUnitBeginFlags(next)
	return nil
}
func (p *NativeUnitResetFlags) UnmarshalJSON(raw []byte) error {
	type plain NativeUnitResetFlags
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if next.Version != rules.NativeUnitResetVersion {
		return ErrNativeUnitMovementUnavailable
	}
	*p = NativeUnitResetFlags(next)
	return nil
}

// resetNativeSourceUnits is the private shared Player::ResetAllMovement kernel,
// not callback admission or an alternative turn driver. The actual source
// handler owns its invocation/order and may only publish the whole source trial.
// Quiescent atomic entry retained for ordinary standalone callers. The global
// session uses the private kernel, never validates/clones transient world state.
func resetNativeSourceUnits(ctx context.Context, state *State, actor string, runtime *rules.RuntimeRules) error {
	if ctx == nil || state == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	next, err := canonicalClone(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&next, *state)
	if err := resetNativeSourceUnitsInTrial(ctx, &next, actor, runtime); err != nil {
		return err
	}
	if err := ValidateState(next); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = next
	return nil
}

func resetNativeSourceUnitsInTrial(ctx context.Context, state *State, actor string, runtime *rules.RuntimeRules) error {
	if ctx == nil || state == nil || runtime == nil || runtime.ContentHash != state.Rules.ContentHash || runtime.NativeUnitResetVersion != rules.NativeUnitResetVersion || state.NativeSourcePreflight {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	cohort, err := SourceActorUnitRoster(*state, actor)
	if err != nil {
		return err
	}
	dead := make([]string, 0)
	// Reset the entire actual m_all_units cohort BEFORE source KillList. A
	// carrier's death must not prevent its cargo's earlier reset callback.
	for _, id := range cohort {
		if err := ctx.Err(); err != nil {
			return err
		}
		unit, known := unitByID(*state, id)
		if !known || unit.OwnerID != actor {
			return ErrNativePhysicalOrderUnknown
		}
		alive, err := resetNativeSourceUnit(ctx, state, unit, runtime)
		if err != nil {
			return err
		}
		if !alive {
			dead = append(dead, id)
		}
	}
	// Source DynamicArray::KillList visits the captured logical prefix forward.
	// Do not reproduce its capacity-sized cleanup walk over a length-sized copy.
	for _, id := range dead {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, alive := unitByID(*state, id); !alive {
			continue
		} // actual earlier carrier death
		if !nativeMaterialEnabled(runtime) {
			return fmt.Errorf("source reset fuel death callbacks unavailable: %w", ErrNativeEconomyUnavailable)
		}
		if err := killNativeUnitInTrial(ctx, state, id, NativeUnitDeathOutOfFuel, "", runtime); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return state.NativePhysicalOrderError
}

func resetNativeSourceUnit(ctx context.Context, state *State, unit *Unit, runtime *rules.RuntimeRules) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if unit.FirstMove == nil || unit.NativeMovement == nil || unit.NativeMovement.ResetFlags == nil || unit.NativeMovement.ResetFlags.Version != rules.NativeUnitResetVersion {
		return false, ErrNativeUnitMovementUnavailable
	}
	if _, err := CurrentUnitMovement(*unit); err != nil {
		return false, err
	}
	health, err := CurrentUnitHealth(*unit)
	if err != nil {
		return false, err
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known {
		return false, ErrNativeUnitMovementUnavailable
	}
	wonder := ownerWonderEffectSum(*state, unit.OwnerID, EffectIncreaseBoatMovement)
	feat := ownerEffectSum(*state, unit.OwnerID, EffectIncreaseBoatMovement)
	current, err := rules.SourceUnitResetMovement(definition, health, wonder, feat)
	if err != nil {
		return false, err
	}
	entrench := unit.NativeMovement.ResetFlags.Entrenching && *unit.FirstMove
	if err := SetNativeUnitMovement(unit, current); err != nil {
		return false, err
	}
	if entrench {
		unit.Fortified = true
		unit.NativeMovement.ResetFlags.Entrenching = false
	}
	first := true
	unit.FirstMove = &first
	unit.NativeMovement.ResetFlags.PerformedSpaceTransition = false
	if !hasEffect(unit.Effects, EffectNoFuelThenCrash) {
		return true, nil
	}
	if unit.InSpace && unit.TransportID == "" && !knownSourceOrbit(*state, *unit) {
		// CheckForRefuel uses the source m_pos even in space. Unbound legacy
		// orbital state has no launch position and cannot prove NONE.
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	refuel, err := nativeUnitCanRefuel(*state, *unit, runtime)
	if err != nil {
		return false, err
	}
	if refuel {
		unit.Fuel = unit.MaxFuel
	}
	// CheckForRefuel normally clears movement; ResetMovement explicitly restores
	// the newly computed double afterwards. Refuel grants no extra reset points.
	return unit.Fuel > 0, nil
}
