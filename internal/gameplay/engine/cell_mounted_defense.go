package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

func cellMountedDefenseSelected(runtime *rules.RuntimeRules) bool {
	if runtime == nil {
		return false
	}
	for _, u := range runtime.Units {
		if u.MountedDefense != nil {
			return true
		}
	}
	return false
}
func cellMountedDefenseBonus(runtime *rules.RuntimeRules, defender, attacker Unit) (float64, error) {
	d, known := runtime.Unit(defender.TypeID)
	if !known {
		return 0, errCellCombatUnavailable
	}
	a, known := runtime.Unit(attacker.TypeID)
	if !known {
		return 0, errCellCombatUnavailable
	}
	value, known, err := rules.CorrectedMountedDefenseBonus(d, a)
	if err != nil || !known {
		return 0, errCellCombatUnavailable
	}
	return value, nil
}
