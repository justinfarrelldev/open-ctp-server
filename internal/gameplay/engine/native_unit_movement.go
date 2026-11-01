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
	Version string  `json:"version"`
	Current float64 `json:"current"`
}

func validNativeUnitMovement(p *NativeUnitMovement) bool {
	return p != nil && p.Version == NativeUnitMovementVersion && p.Current >= 0 && p.Current <= math.MaxInt32 && !math.IsNaN(p.Current) && !math.IsInf(p.Current, 0)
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
	next := *unit.NativeMovement
	next.Current = current
	if !validNativeUnitMovement(&next) {
		return fmt.Errorf("invalid native exact movement transition")
	}
	unit.NativeMovement = &next
	unit.Movement = int(math.Floor(current))
	return nil
}
func cloneNativeUnitMovement(p *NativeUnitMovement) *NativeUnitMovement {
	if p == nil {
		return nil
	}
	next := *p
	return &next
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
	unit.NativeMovement = &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: maximum}
	// Source UnitData::Create sets FIRST_MOVE at actual birth, independently
	// of caller-supplied action metadata. This is never a load-time backfill.
	first := true
	unit.FirstMove = &first
	unit.Movement = int(math.Floor(maximum))
	unit.MaxMovement = unit.Movement
	return nil
}
func validateNativeUnitMovementState(state State) error {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return err
	}
	selected := runtime != nil && runtime.NativeUnitMovementVersion == NativeUnitMovementVersion
	for _, unit := range state.Units {
		if !selected {
			if unit.NativeMovement != nil {
				return fmt.Errorf("unselected canonical native movement")
			}
			continue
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
