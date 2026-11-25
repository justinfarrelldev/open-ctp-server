package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// OwnNativeCanSettleWater ports AddSettleTargets1966's source OWN m_all_units
// loop. It is numeric capability data, not a founding/body/source-frame grant.
// Cargo/space remain in the actual player's array. Foreign units, movement
// domains, generic CanSettle and buildable-but-not-existing types are irrelevant.
func OwnNativeCanSettleWater(state State, actor string) (bool, bool, error) {
	if state.NativeSourcePreflight {
		return false, false, ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return false, false, err
	}
	return ownNativeCanSettleWater(state, actor, runtime)
}
func ownNativeCanSettleWater(state State, actor string, runtime *rules.RuntimeRules) (bool, bool, error) {
	if err := validateNativePhysicalOrder(state, runtime); err != nil {
		return false, false, err
	}
	if runtime == nil || state.NativePhysicalOrder == nil {
		return false, false, ErrNativePhysicalOrderUnknown
	}
	index, known := physicalActorRow(state.NativePhysicalOrder, actor)
	if !known {
		return false, false, ErrNativePhysicalOrderUnknown
	}
	if len(state.NativePhysicalOrder.Actors[index].UnitIDs) == 0 {
		return false, true, nil
	}
	// Retain only the own scalar join, not copied units/foreign type facts.
	units := map[string]string{}
	for _, unit := range state.Units {
		if unit.OwnerID == actor {
			units[unit.ID] = unit.TypeID
		}
	}
	traits := map[string]*rules.RuntimeNativeUnitSettlement{}
	for _, definition := range runtime.Units {
		traits[definition.ID] = definition.NativeSettlement
	}
	incomplete := false
	for _, id := range state.NativePhysicalOrder.Actors[index].UnitIDs {
		typeID, known := units[id]
		if !known {
			return false, false, ErrNativePhysicalOrderUnknown
		}
		trait := traits[typeID]
		if trait == nil {
			incomplete = true
			continue
		}
		if err := rules.ValidateNativeUnitSettlement(trait, typeID); err != nil {
			return false, false, err
		}
		if trait.Water {
			return true, true, nil
		}
	}
	return false, !incomplete, nil
}
