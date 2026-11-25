package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// TargetNuclearAttack5200 scans actual own units and calls ClearOrders on each
// nuclear unit's army EVEN WITH NO TARGET CITIES. This closed kernel proves
// those calls see empty heads. It never clears a real/unknown order queue,
// invents targets, assigns weapons, reads foreign inventories or launches.
func nativeSourceNoTargetNuclearOrders(actor string, count int64, units []Unit, armies []Army, runtime *rules.RuntimeRules) ([]string, error) {
	if actor == "" || runtime == nil || count <= 0 {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	byID := make(map[string]Army, len(armies))
	for _, army := range armies {
		if army.OwnerID != actor || army.ID == "" {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		if _, duplicate := byID[army.ID]; duplicate {
			return nil, fmt.Errorf("duplicate source nuclear army")
		}
		byID[army.ID] = army
	}
	clears := []string{}
	seenUnits, seenArmies := map[string]bool{}, map[string]bool{}
	weapons := int64(0)
	for _, unit := range units {
		if unit.OwnerID != actor || unit.ID == "" || seenUnits[unit.ID] {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		seenUnits[unit.ID] = true
		definition, known := runtime.Unit(unit.TypeID)
		if !known || definition.OriginalClass == nil {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		if !definition.OriginalClass.Nuclear {
			continue
		}
		// Cargo/in-space positive targeting needs its own full source writer.
		if unit.TransportID != "" || unit.InSpace || unit.ArmyID == "" {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		army, known := byID[unit.ArmyID]
		if !known || !containsString(army.UnitIDs, unit.ID) || !nativeArmyOrdersKnownEmpty(army) {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		weapons++
		if !seenArmies[army.ID] {
			clears = append(clears, army.ID)
			seenArmies[army.ID] = true
		}
	}
	if weapons != count {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	return clears, nil
}
