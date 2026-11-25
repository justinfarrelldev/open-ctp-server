package ai

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Opponent-specific GetDefense terms are distinct from GetArmyStrength's
// base map threat. Neither private foreign HP nor terrain/city bonuses enter.
func observedPairDefenseCounter(attacker, defender rules.RuntimeUnitDefinition) bool {
	if defender.TacticalClass == nil || rules.ValidateUnitTacticalClass(defender.TacticalClass) != nil {
		return false
	}
	base := defender.TacticalClass.Defense
	mounted, known, err := rules.CorrectedMountedDefenseBonusWithBase(defender, attacker, base)
	if err == nil && known && mounted > 0 {
		return true
	}
	air, known, err := rules.OriginalAirDefenseBonusWithBase(defender, attacker, base)
	return err == nil && known && air > 0
}
