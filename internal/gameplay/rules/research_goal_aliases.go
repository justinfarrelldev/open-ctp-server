package rules

import "fmt"

// Opt-in contract: unit/building/wonder Prerequisites are the released SINGLE
// EnableAdvance slot (empty means explicitly no enabling advance), not a generic
// conjunction from synthetic records. Native commands/offers are required too.
const OriginalResearchGoalAliasesVersion = "ctp2-source-research-goal-aliases-v1"

func validateResearchGoalAliases(runtime RuntimeRules) error {
	if runtime.ResearchGoalAliasesVersion == "" {
		return nil
	}
	if runtime.ResearchGoalAliasesVersion != OriginalResearchGoalAliasesVersion || runtime.ResearchCommandsVersion != OriginalResearchCommandsVersion || runtime.ResearchOffers == nil {
		return fmt.Errorf("unsupported/unbound native research DB goal aliases")
	}
	edges := 0
	for _, advance := range runtime.Advances {
		if len(advance.Prerequisites) > MaxResearchOfferPrerequisiteEdges-edges {
			return fmt.Errorf("native research alias prerequisite graph exceeds bound")
		}
		edges += len(advance.Prerequisites)
	}
	for _, unit := range runtime.Units {
		if len(unit.Prerequisites) > 1 {
			return fmt.Errorf("native research unit alias needs single EnableAdvance slot")
		}
	}
	for _, item := range runtime.Production {
		if (item.Kind == "building" || item.Kind == "wonder") && len(item.Prerequisites) > 1 {
			return fmt.Errorf("native research production alias needs single EnableAdvance slot")
		}
	}
	return nil
}

// ResolveResearchGoalAlias uses immutable named records, never native numeric
// unchecked indexes, first-prerequisite guesses or buildability/city/price gates.
// Source SetResearchGoal maps ONLY this enabling advance, not the whole object's
// prerequisite/obsolete/government/building conditions. No-enable is not record0.
func ResolveResearchGoalAlias(runtime RuntimeRules, kind, id string) (string, error) {
	if runtime.ResearchGoalAliasesVersion != OriginalResearchGoalAliasesVersion || id == "" {
		return "", fmt.Errorf("native research goal alias unavailable")
	}
	var slots []string
	switch kind {
	case "advance":
		if _, known := runtime.Advance(id); known {
			return id, nil
		}
	case "unit":
		if unit, known := runtime.Unit(id); known {
			slots = unit.Prerequisites
		}
	case "government":
		if government, known := runtime.Government(id); known && government.EnableAdvanceID != "" {
			slots = []string{government.EnableAdvanceID}
		}
	case "building", "wonder":
		for _, item := range runtime.Production {
			if item.ID == id && item.Kind == kind {
				slots = item.Prerequisites
				break
			}
		}
	default:
		return "", fmt.Errorf("unsupported native research goal database")
	}
	if len(slots) != 1 {
		return "", fmt.Errorf("native research goal alias needs actual single enabling advance")
	}
	if _, known := runtime.Advance(slots[0]); !known {
		return "", fmt.Errorf("native research goal alias references unknown advance")
	}
	return slots[0], nil
}
