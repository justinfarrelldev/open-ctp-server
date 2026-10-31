package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Ordinary commands use their already validated SAME canonical frame. The
// inspector additionally admits complete source-array/member closure once,
// not once per quoted unit.
// Only genuine selected singleton armies change the old ungrouped-unit gate;
// this is not the full grouped ArmyData::Settle event body.
func foundingUnitEligiblePrepared(state *State, unit Unit, runtime *rules.RuntimeRules, army *Army) bool {
	if unit.TransportID != "" || !hasEffect(unit.Effects, EffectSettler) {
		return false
	}
	native, err := nativeArmyRosterEnabledWithRuntime(state, runtime)
	if err != nil {
		return false
	}
	if !native {
		return unit.ArmyID == ""
	}
	return !unit.InSpace && unit.TileID != "" && nativeSingletonMember(unit, army)
}

// FoundingUnitEligible quotes only this owned physical SUBJECT gate. Visibility
// still supplies its observed site restriction; ordinary founding revalidates
// actual sites and all other command rules. No current hidden city scan occurs.
func (i *Inspector) FoundingUnitEligible(unitID, actor string) bool {
	if i == nil {
		return false
	}
	i.prepareNativeUnitSubjects()
	owner, known := i.nativeFoundingUnits[unitID]
	return known && owner == actor
}

// NativeSingletonUnit is a read-only owned subject quote, never a source
// callback/command permission or a singleton inferred from a caller DTO.
func (i *Inspector) NativeSingletonUnit(unitID, actor string) bool {
	if i == nil {
		return false
	}
	i.prepareNativeUnitSubjects()
	owner, known := i.nativeSingletonUnits[unitID]
	return known && owner == actor
}
func (i *Inspector) prepareNativeUnitSubjects() {
	i.nativeUnitSubjectsOnce.Do(func() {
		native, err := nativeArmyRosterEnabledWithRuntime(&i.state, i.runtime)
		if err != nil {
			return
		}
		if native && (validateNativeArmyRoster(i.state) != nil || validateNativePhysicalOrder(i.state) != nil) {
			return
		}
		singletons := map[string]Army{}
		if native {
			for _, army := range i.state.Armies {
				if len(army.UnitIDs) == 1 {
					singletons[army.ID] = army
				}
			}
		}
		i.nativeFoundingUnits = map[string]string{}
		i.nativeSingletonUnits = map[string]string{}
		for _, unit := range i.state.Units {
			var army *Army
			if actual, known := singletons[unit.ArmyID]; known {
				army = &actual
			}
			if native && nativeSingletonMember(unit, army) {
				i.nativeSingletonUnits[unit.ID] = unit.OwnerID
			}
			if foundingUnitEligiblePrepared(&i.state, unit, i.runtime, army) {
				i.nativeFoundingUnits[unit.ID] = unit.OwnerID
			}
		}
	})
}
