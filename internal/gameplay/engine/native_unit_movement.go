package engine

import (
	"errors"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeUnitMovementVersion = rules.NativeUnitMovementVersion

var ErrNativeUnitMovementUnavailable = errors.New("native exact unit movement unavailable")

// Current is UnitData.m_movement_points, not an integer step allowance. The
// legacy Movement field is a floor display mirror only under this profile.
type NativeUnitMovement struct {
	ResetFlags *NativeUnitResetFlags `json:"reset_flags,omitempty"`
	Version    string                `json:"version"`
	Current    float64               `json:"current"`
}

func validNativeUnitMovement(p *NativeUnitMovement) bool {
	return p != nil && p.Version == NativeUnitMovementVersion && p.Current >= 0 && p.Current <= math.MaxInt32 && !math.IsNaN(p.Current) && !math.IsInf(p.Current, 0) && (p.ResetFlags == nil || p.ResetFlags.Version == rules.NativeUnitResetVersion && (p.ResetFlags.Begin == nil || p.ResetFlags.Begin.Version == rules.NativeUnitBeginVersion))
}
func (p *NativeUnitMovement) UnmarshalJSON(raw []byte) error {
	type plain NativeUnitMovement
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	if !validNativeUnitMovement((*NativeUnitMovement)(&next)) {
		return ErrNativeUnitMovementUnavailable
	}
	*p = NativeUnitMovement(next)
	return nil
}
func CurrentUnitMovement(unit Unit) (float64, error) {
	if !validNativeUnitMovement(unit.NativeMovement) || unit.Movement != int(math.Floor(unit.NativeMovement.Current)) {
		return 0, ErrNativeUnitMovementUnavailable
	}
	return unit.NativeMovement.Current, nil
}
func SetNativeUnitMovement(unit *Unit, current float64) error {
	if unit == nil || !validNativeUnitMovement(unit.NativeMovement) {
		return ErrNativeUnitMovementUnavailable
	}
	next := cloneNativeUnitMovement(unit.NativeMovement)
	next.Current = current
	if !validNativeUnitMovement(next) {
		return fmt.Errorf("invalid native exact movement transition")
	}
	unit.NativeMovement = next
	unit.Movement = int(math.Floor(current))
	return nil
}

// SourceMovementRemaining is pure allowance arithmetic, not command permission.
// FIRST_MOVE is explicit source history; unknown history grants no exception.
func SourceMovementRemaining(current, cost float64, first *bool) (float64, bool) {
	if current < 0 || current > math.MaxInt32 || cost <= 0 || math.IsNaN(current) || math.IsInf(current, 0) || math.IsNaN(cost) || math.IsInf(cost, 0) {
		return current, false
	}
	if current < cost && (first == nil || !*first) {
		return current, false
	}
	return max(0, current-cost), true
}

func unitMovementRemaining(unit Unit, cost int, first *bool) (Unit, bool, error) {
	if unit.NativeMovement == nil {
		remaining, allowed := MovementRemaining(unit.Movement, cost, first)
		unit.Movement = remaining
		return unit, allowed, nil
	}
	current, err := CurrentUnitMovement(unit)
	if err != nil {
		return Unit{}, false, err
	}
	remaining, allowed := SourceMovementRemaining(current, float64(cost), first)
	if !allowed {
		return unit, false, nil
	}
	if err := SetNativeUnitMovement(&unit, remaining); err != nil {
		return Unit{}, false, err
	}
	return unit, true, nil
}

func clearUnitMovement(unit *Unit) error {
	if unit.NativeMovement != nil {
		return SetNativeUnitMovement(unit, 0)
	}
	unit.Movement = 0
	return nil
}

// A debit is not allowance admission. Native FIRST_MOVE/readiness and normal
// target/cost authority are checked by the caller before this source clamp.
func deductUnitMovement(unit *Unit, cost int) error {
	if cost < 0 {
		return fmt.Errorf("negative movement debit")
	}
	if unit.NativeMovement != nil {
		current, err := CurrentUnitMovement(*unit)
		if err != nil {
			return err
		}
		return SetNativeUnitMovement(unit, max(0, current-float64(cost)))
	}
	unit.Movement = max(0, unit.Movement-cost)
	return nil
}

func cloneNativeUnitMovement(p *NativeUnitMovement) *NativeUnitMovement {
	if p == nil {
		return nil
	}
	next := *p
	if p.ResetFlags != nil {
		flags := *p.ResetFlags
		flags.Begin = copyMapValue(p.ResetFlags.Begin)
		next.ResetFlags = &flags
	}
	return &next
}

// CloneNativeUnitMovement owns the optional reset flags as well as the scalar.
func CloneNativeUnitMovement(p *NativeUnitMovement) *NativeUnitMovement {
	return cloneNativeUnitMovement(p)
}

func nativeUnitMaximumMovement(state State, unit Unit, runtime *rules.RuntimeRules) (float64, error) {
	if runtime == nil || runtime.NativeUnitMovementVersion != NativeUnitMovementVersion {
		return 0, ErrNativeUnitMovementUnavailable
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.NativeMovement == nil {
		return 0, ErrNativeUnitMovementUnavailable
	}
	maximum := definition.NativeMovement.Maximum
	if definition.Mobility == nil {
		return 0, ErrNativeUnitMovementUnavailable
	}
	mask := definition.Mobility.Movement
	if mask&(rules.NativeMoveSea|rules.NativeMoveShallowWater) != 0 {
		// Source separately ignores nonpositive wonder/feat boat bonuses.
		maximum += float64(max(0, ownerWonderEffectSum(state, unit.OwnerID, EffectIncreaseBoatMovement)))
		maximum += float64(max(0, ownerEffectSum(state, unit.OwnerID, EffectIncreaseBoatMovement)))
	}
	if maximum < 0 || maximum > math.MaxInt32 || math.IsNaN(maximum) || math.IsInf(maximum, 0) {
		return 0, fmt.Errorf("native effective movement overflow")
	}
	return maximum, nil
}
func initializeNativeUnitMovementAtBirth(state *State, unit *Unit) error {
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeUnitMovementVersion == "" {
		return nil
	}
	if unit.NativeMovement != nil {
		return fmt.Errorf("native unit birth cannot import existing movement")
	}
	maximum, err := nativeUnitMaximumMovement(*state, *unit, runtime)
	if err != nil {
		return err
	}
	definition, _ := runtime.Unit(unit.TypeID)
	unit.NativeMovement = &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: maximum}
	if runtime.NativeUnitResetVersion == rules.NativeUnitResetVersion {
		unit.NativeMovement.ResetFlags = &NativeUnitResetFlags{Version: rules.NativeUnitResetVersion}
		if definition.NativeBegin != nil {
			unit.NativeMovement.ResetFlags.Begin = &NativeUnitBeginFlags{Version: rules.NativeUnitBeginVersion}
		}
		unit.Fortified = false
	}
	// Source UnitData::Create sets FIRST_MOVE at actual birth, independently
	// of caller-supplied action metadata. This is never a load-time backfill.
	first := true
	unit.FirstMove = &first
	unit.Movement = int(math.Floor(maximum))
	unit.MaxMovement = unit.Movement
	return nil
}
func validateNativeUnitMovementState(state State, admitted ...*rules.RuntimeRules) error {
	runtime, err := nativeValidationRuntime(state, admitted)
	if err != nil {
		return err
	}
	return validateNativeUnitMovementWithRuntime(state, runtime)
}

func validateNativeUnitMovementWithRuntime(state State, runtime *rules.RuntimeRules) error {
	selected := runtime != nil && runtime.NativeUnitMovementVersion == NativeUnitMovementVersion
	for _, unit := range state.Units {
		if !selected {
			if unit.NativeMovement != nil {
				return fmt.Errorf("unselected canonical native movement")
			}
			continue
		}
		if runtime.NativeUnitResetVersion == rules.NativeUnitResetVersion {
			if unit.NativeMovement == nil || unit.NativeMovement.ResetFlags == nil || unit.NativeMovement.ResetFlags.Version != rules.NativeUnitResetVersion || unit.FirstMove == nil {
				return ErrNativeUnitMovementUnavailable
			}
		} else if unit.NativeMovement != nil && unit.NativeMovement.ResetFlags != nil {
			return fmt.Errorf("unselected native movement reset flags")
		}
		if _, err := CurrentUnitMovement(unit); err != nil {
			return err
		}
		maximum, err := nativeUnitMaximumMovement(state, unit, runtime)
		if err != nil {
			return err
		}
		if unit.MaxMovement != int(math.Floor(maximum)) {
			return fmt.Errorf("native movement compatibility maximum diverged")
		}
	}
	return nil
}
