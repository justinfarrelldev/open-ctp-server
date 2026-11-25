package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

func cellTacticalClassSelected(runtime *rules.RuntimeRules) bool {
	if runtime != nil {
		for _, unit := range runtime.Units {
			if unit.TacticalClass != nil {
				return true
			}
		}
	}
	return false
}
func cellPinnedTacticalKind(unit Unit, runtime *rules.RuntimeRules) (cellCombatKind, error) {
	if runtime == nil {
		return 0, errCellCombatUnavailable
	}
	definition, known := runtime.Unit(unit.TypeID)
	if !known {
		return 0, errCellCombatUnavailable
	}
	class, known, err := rules.OriginalTacticalClass(definition)
	if err != nil || !known {
		return 0, errCellCombatUnavailable
	}
	switch class {
	case rules.TacticalAir:
		return cellAir, nil
	case rules.TacticalNaval:
		return cellNaval, nil
	case rules.TacticalFlanker:
		return cellFlanker, nil
	case rules.TacticalGround:
		return cellGround, nil
	case rules.TacticalNoncombat:
		return cellNoncombat, nil
	}
	return 0, errCellCombatUnavailable
}
