package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

type cellFieldStats struct{ offense, defense, ranged, damage, armor float64 }

// Only cached FillFrom values. Dynamic pair modifiers/SLIC are separate. HP
// remains the current canonical raw/effective authority, never a DB default.
func cellUnitFieldStats(unit Unit, runtime *rules.RuntimeRules, source bool) (cellFieldStats, error) {
	if !source {
		return cellFieldStats{offense: float64(unit.Attack), defense: float64(unit.Defense), ranged: float64(unit.Ranged), damage: float64(unit.Firepower), armor: float64(unit.Armor)}, nil
	}
	if runtime == nil || runtime.CachedBattleStatsVersion != rules.CachedBattleStatsVersion {
		return cellFieldStats{}, errCellCombatUnavailable
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known {
		return cellFieldStats{}, errCellCombatUnavailable
	}
	p := definition.TacticalClass
	if p == nil || rules.ValidateUnitTacticalClass(p) != nil || p.Armor <= 0 {
		return cellFieldStats{}, errCellCombatUnavailable
	}
	return cellFieldStats{offense: p.Attack, defense: p.Defense, ranged: p.Ranged, damage: p.Firepower, armor: p.Armor}, nil
}
