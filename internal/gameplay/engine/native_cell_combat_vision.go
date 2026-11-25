package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// ArmyData::Fight6547 -> Unit::ForceVisibleThisTurn -> ForceVisibleDuration(0).
// Duration0 writes ONLY the current temporary bit; it does not create direct
// sight, change ever-visible, or write either future ring slot. The canonical
// participant-history writer is separate from presentation audience policy.
func nativeCellCombatVisionInputs(state State, target *preparedArmyCombatTarget, r *rules.RuntimeRules) error {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return nil
	}
	if target == nil || target.attackers == nil {
		return ErrNativeSourceFrameUnavailable
	}
	for _, actor := range []string{target.attackers.OwnerID, target.defenderOwner} {
		p, known := playerByIDValue(state, actor)
		if !known || p.NativeIndex == nil || *p.NativeIndex < 0 || *p.NativeIndex >= rules.OriginalMaxPlayers {
			return ErrNativeSourceFrameUnavailable
		}
	}
	for _, side := range [][]*Unit{target.attackerUnits, target.defenderUnits} {
		for _, unit := range side {
			if unit == nil || unit.NativeVision == nil || unit.NativeVision.Version != nativeUnitVisionVersion {
				return ErrNativeSourceFrameUnavailable
			}
		}
	}
	return nil
}

func forceNativeCellCombatVision(state *State, target *preparedArmyCombatTarget, r *rules.RuntimeRules) error {
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return nil
	}
	if err := nativeCellCombatVisionInputs(*state, target, r); err != nil {
		return err
	}
	attacker, _ := playerByIDValue(*state, target.attackers.OwnerID)
	defender, _ := playerByIDValue(*state, target.defenderOwner)
	for side, units := range [][]*Unit{target.attackerUnits, target.defenderUnits} {
		viewer := *defender.NativeIndex
		if side == 1 {
			viewer = *attacker.NativeIndex
		}
		for _, unit := range units {
			unit.NativeVision = cloneNativeUnitVision(unit.NativeVision)
			unit.NativeVision.Temporary |= uint32(1) << uint(viewer)
		}
	}
	return nil
}
