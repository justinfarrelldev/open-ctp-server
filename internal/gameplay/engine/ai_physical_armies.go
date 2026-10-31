package engine

import (
	"fmt"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// UnitIDs is the actual source-ordered sole canonical member array. Versionless
// historical groups are UNKNOWN order and never gain a source-order claim.
type AIPhysicalArmyFact struct {
	ArmyID             string                       `json:"army_id"`
	MemberOrderVersion rules.ArmyMemberOrderProfile `json:"member_order_version"`
	UnitIDs            []string                     `json:"unit_ids"`
}

func (a *AIPhysicalArmyFact) UnmarshalJSON(raw []byte) error {
	var v AIPhysicalArmyFact
	if err := decodePhysicalOrderObject(raw, map[string]any{"army_id": &v.ArmyID, "member_order_version": &v.MemberOrderVersion, "unit_ids": &v.UnitIDs}); err != nil {
		return err
	}
	*a = v
	return nil
}

func physicalArmyFacts(state *State, actor string, referenced map[string]bool) []AIPhysicalArmyFact {
	var out []AIPhysicalArmyFact
	for _, army := range state.Armies {
		if army.OwnerID != actor || army.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion {
			continue
		}
		touches := false
		for _, id := range army.UnitIDs {
			touches = touches || referenced[id]
		}
		if touches {
			out = append(out, AIPhysicalArmyFact{ArmyID: army.ID, MemberOrderVersion: army.MemberOrderVersion, UnitIDs: append([]string(nil), army.UnitIDs...)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ArmyID < out[j].ArmyID })
	return out
}
func validatePhysicalArmyFacts(armies []AIPhysicalArmyFact, units []AIPhysicalUnitFact) error {
	byID := map[string]AIPhysicalUnitFact{}
	counts := map[string]int{}
	for _, unit := range units {
		byID[unit.UnitID] = unit
		if unit.ArmyID != "" {
			counts[unit.ArmyID]++
		}
	}
	previous := ""
	for _, army := range armies {
		if !physicalBodyToken(army.ArmyID) || army.MemberOrderVersion != rules.OriginalArmyMemberOrderVersion || previous != "" && army.ArmyID <= previous || len(army.UnitIDs) == 0 || len(army.UnitIDs) > maxArmySize || len(army.UnitIDs) != counts[army.ArmyID] {
			return fmt.Errorf("invalid actual physical army reference")
		}
		previous = army.ArmyID
		seen := map[string]bool{}
		for _, id := range army.UnitIDs {
			unit, exists := byID[id]
			if !exists || unit.ArmyID != army.ArmyID || seen[id] {
				return fmt.Errorf("rebound actual ordered army membership")
			}
			seen[id] = true
		}
	}
	return nil
}
func cloneAIPhysicalArmies(input []AIPhysicalArmyFact) []AIPhysicalArmyFact {
	if input == nil {
		return nil
	}
	out := append([]AIPhysicalArmyFact{}, input...)
	for i := range out {
		out[i].UnitIDs = append([]string(nil), input[i].UnitIDs...)
	}
	return out
}
