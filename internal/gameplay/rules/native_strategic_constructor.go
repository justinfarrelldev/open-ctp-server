package rules

import (
	"fmt"
	"strings"
)

// Independent source bit predicates, not mutually exclusive invented enums.
// Barbarian means PERSONALITY ordinal0, not player/civilization ordinal0.
type OriginalAIStrategicPersonality struct {
	Barbarian                                              bool
	Scientist, Military, Economic, Ecotopian, Diplomatic   bool
	ExpansionMinimum, ExpansionMaximum                     bool
	ExplorationMinimal, ExplorationMedium, ExplorationWide bool
	Aggressive, Chaotic, Evil                              bool
}

// InitialStrategicBase is only Diplomat::InitStrategicState, never a dynamic
// Next callback. This single chooser is shared by ordinary birth and AI policy.
func InitialStrategicBase(p OriginalAIStrategicPersonality) string {
	switch {
	case p.Barbarian:
		return "STRATEGY_BARBARIAN"
	case p.Scientist:
		return "STRATEGY_SCIENTIST_DEFAULT"
	case p.Military:
		return "STRATEGY_MILITARIST_DEFAULT"
	case p.Economic:
		return "STRATEGY_ECONOMIC_DEFAULT"
	case p.Ecotopian:
		return "STRATEGY_ECOTOPIAN_DEFAULT"
	case p.Diplomatic:
		return "STRATEGY_DIPLOMATIC_DEFAULT"
	default:
		return "STRATEGY_DEFAULT"
	}
}

// OriginalPersonalityPredicate reads source bit groups from an already admitted,
// owned record. This utility is NOT actual participant/source admission.
func OriginalPersonalityPredicate(record RetailRawRecord) func(string, string) bool {
	return func(group, flag string) bool {
		for _, field := range record.Fields {
			if !strings.EqualFold(field.Key, group) {
				continue
			}
			for _, value := range field.Values {
				if strings.EqualFold(value, flag) {
					return true
				}
			}
		}
		return false
	}
}

func OriginalStrategicPersonality(indexed OriginalAIIndexedRecord) OriginalAIStrategicPersonality {
	has := OriginalPersonalityPredicate(indexed.Record)
	return OriginalAIStrategicPersonality{
		Barbarian: indexed.Ordinal == 0,
		Scientist: has("Discovery", "Scientist"), Military: has("Discovery", "Military"), Economic: has("Discovery", "Economic"), Ecotopian: has("Discovery", "Ecotopian"), Diplomatic: has("Discovery", "Diplomatic"),
		ExpansionMinimum: has("Expansion", "Minimum"), ExpansionMaximum: has("Expansion", "Maximum"),
		ExplorationMinimal: has("Exploration", "Minimal"), ExplorationMedium: has("Exploration", "Medium"), ExplorationWide: has("Exploration", "Wide"),
		Aggressive: has("Conquest", "Agressive"), Chaotic: has("Trustworthiness", "Chaotic"), Evil: has("Alignment", "Evil"),
	}
}

// InitialStrategicPolicy compiles actual initial retained constructor masks and
// values from this immutable program. It does not prove a participant's birth.
func (p *OriginalAIProgram) InitialStrategicPolicy(personalityID string) (OriginalAIRetainedStrategy, error) {
	if p != nil {
		if base, ok := p.initialBases[personalityID]; ok {
			return OriginalAIRetainedStrategy{Version: OriginalAIRetainedStrategyVersion, CatalogHash: p.ContentHash(), Base: base, Overlays: []string{}}, nil
		}
	}
	return p.compileInitialStrategicPolicy(personalityID)
}
func (p *OriginalAIProgram) compileInitialStrategicPolicy(personalityID string) (OriginalAIRetainedStrategy, error) {
	indexed, known := p.Record("Personality", personalityID)
	if !known {
		return OriginalAIRetainedStrategy{}, fmt.Errorf("source constructor personality unavailable")
	}
	return p.NewRetainedStrategy(InitialStrategicBase(OriginalStrategicPersonality(indexed)))
}
