package retail

import (
	"fmt"
	"strings"
)

type DiplomaticWarOpponent struct {
	PlayerID         string
	AtWar, Barbarian bool
	// Source comparison direction: opponent's strength relative to the viewer.
	Relative DiplomaticStrengthKnowledge
}
type DiplomaticEnemySelection struct {
	ViewerID, PlayerID string
	Known, Estimated   bool
}

func (selection DiplomaticEnemySelection) Allows(target string) DiplomaticDecision {
	if !selection.Known || strings.TrimSpace(target) == "" || target == selection.ViewerID {
		return DiplomaticDecision{}
	}
	return DiplomaticDecision{Known: true, Value: selection.PlayerID == "" || selection.PlayerID == target, Estimated: selection.Estimated}
}

// SelectObservedWarEnemy preserves source first-input ties among current wars,
// excluding barbarians. AI-024 fixes the VERY_STRONG initial-sentinel hole and
// wrong self-variable; AI-001/024 exclude actual global statistics and unprojected
// human/controller bias. The producer must supply the complete own war roster.
func SelectObservedWarEnemy(viewerID string, opponents []DiplomaticWarOpponent) (DiplomaticEnemySelection, error) {
	if strings.TrimSpace(viewerID) == "" || len(opponents) > 64 {
		return DiplomaticEnemySelection{}, fmt.Errorf("invalid observed war-enemy identity/roster")
	}
	result := DiplomaticEnemySelection{ViewerID: viewerID, Known: true}
	seen := make(map[string]bool, len(opponents))
	found := false
	minimum := DiplomaticVeryStrong
	for _, opponent := range opponents {
		if strings.TrimSpace(opponent.PlayerID) == "" || seen[opponent.PlayerID] || opponent.PlayerID == viewerID && opponent.AtWar {
			return DiplomaticEnemySelection{}, fmt.Errorf("invalid/duplicate/self observed war opponent")
		}
		seen[opponent.PlayerID] = true
		if err := validateDiplomaticRelative(opponent.Relative); err != nil {
			return DiplomaticEnemySelection{}, err
		}
		if opponent.PlayerID == viewerID || !opponent.AtWar || opponent.Barbarian {
			continue
		}
		if !opponent.Relative.Known {
			result.Known = false
			continue
		}
		result.Estimated = result.Estimated || opponent.Relative.Estimated
		if !found || opponent.Relative.Category < minimum {
			minimum = opponent.Relative.Category
			result.PlayerID = opponent.PlayerID
			found = true
		}
	}
	if !result.Known {
		result.PlayerID = ""
	}
	return result, nil
}
