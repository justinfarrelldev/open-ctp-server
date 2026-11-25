package diplomacy

import (
	"fmt"
	"strings"
)

type DiplomaticWarOpponent struct {
	PlayerID         string
	AtWar, Barbarian bool
	// Opponent's strength relative to viewer, not the inverse comparison.
	Relative DiplomaticStrengthKnowledge
}
type DiplomaticEnemySelection struct {
	ViewerID, PlayerID string
	Known, Estimated   bool
	candidates         []string
	completeRoster     bool
}

func (selection DiplomaticEnemySelection) Allows(target string) DiplomaticDecision {
	if strings.TrimSpace(target) == "" || target == selection.ViewerID {
		return DiplomaticDecision{}
	}
	if selection.Known {
		return DiplomaticDecision{Known: true, Value: selection.PlayerID == "" || selection.PlayerID == target, Estimated: selection.Estimated}
	}
	if selection.completeRoster {
		for _, id := range selection.candidates {
			if id == target {
				return DiplomaticDecision{}
			}
		}
		return DiplomaticKnown(false) // Any possible minimum is an actual current enemy.
	}
	return DiplomaticDecision{}
}

// Source IsBestHotwarEnemy, with AI-024's first real minimum (including all
// VERY_STRONG), proper self exclusion and no foreign controller-type bias.
// Unknown category spans the enum's full range. Select an identity only when
// EVERY possible completion picks it under source first-input ties; otherwise
// no guessed category, lexical tie or global foreign census is used.
func SelectObservedWarEnemy(viewerID string, opponents []DiplomaticWarOpponent) (DiplomaticEnemySelection, error) {
	if strings.TrimSpace(viewerID) == "" || len(opponents) > 64 {
		return DiplomaticEnemySelection{}, fmt.Errorf("invalid observed war-enemy identity/roster")
	}
	result := DiplomaticEnemySelection{ViewerID: viewerID, Known: true, completeRoster: true}
	seen := map[string]bool{}
	candidates := []DiplomaticWarOpponent{}
	for _, opponent := range opponents {
		if strings.TrimSpace(opponent.PlayerID) == "" || seen[opponent.PlayerID] || opponent.PlayerID == viewerID && opponent.AtWar {
			return DiplomaticEnemySelection{}, fmt.Errorf("invalid/duplicate/self observed war opponent")
		}
		seen[opponent.PlayerID] = true
		if err := ValidateDiplomaticRelative(opponent.Relative); err != nil {
			return DiplomaticEnemySelection{}, err
		}
		if opponent.PlayerID == viewerID || !opponent.AtWar || opponent.Barbarian {
			continue
		}
		candidates = append(candidates, opponent)
		result.candidates = append(result.candidates, opponent.PlayerID)
	}
	if len(candidates) == 0 {
		return result, nil
	} // Original unrestricted-candidate result.
	bounds := func(value DiplomaticStrengthKnowledge) (DiplomaticStrength, DiplomaticStrength) {
		if value.Known {
			return value.Category, value.Category
		}
		return DiplomaticVeryWeak, DiplomaticVeryStrong
	}
	for i, candidate := range candidates {
		_, high := bounds(candidate.Relative)
		certain := true
		estimated := candidate.Relative.Estimated
		for j, other := range candidates {
			if i == j {
				continue
			}
			low, _ := bounds(other.Relative)
			if j < i && high >= low || j > i && high > low {
				certain = false
				break
			}
			estimated = estimated || other.Relative.Estimated
		}
		if certain {
			result.PlayerID = candidate.PlayerID
			result.Estimated = estimated
			return result, nil
		}
	}
	result.Known = false
	return result, nil
}
