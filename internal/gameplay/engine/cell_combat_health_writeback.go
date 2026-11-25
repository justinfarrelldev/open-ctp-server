package engine

import "math"

// Exact writeback extracted from the ordinary resolver for reuse by source
// RunCombat integration. This helper alone is not a source event producer.
// The field stores effective HP; canonical native/legacy authorities store
// raw HP. Never compound readiness by writing an effective value as raw.
func writeCellCombatHealth(state *State, battle *cellCombatBattle, scales map[string]float64) error {
	if state == nil || battle == nil || battle.attackers == nil || battle.defenders == nil {
		return errCellCombatUnavailable
	}
	for _, side := range []*cellCombatField{battle.attackers, battle.defenders} {
		for _, member := range side.members {
			unit, known := unitByID(*state, member.id)
			scale, bound := scales[member.id]
			if !known || !bound || scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
				return errCellCombatUnavailable
			}
			current := member.hp / scale
			var err error
			if unit.NativeHealth != nil {
				err = SetNativeUnitHealth(unit, current)
			} else {
				err = setLegacyExactHealth(unit, current)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}
