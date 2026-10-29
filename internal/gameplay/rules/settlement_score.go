package rules

import (
	"fmt"
	"math"
)

const CellSettlementScoreVersion = "ctp2-cell-settlement-score-v1"

func validateCellSettlementScores(movement RuntimeMovement) error {
	if movement.SettlementScoreVersion == "" {
		for _, terrain := range movement.Terrains {
			if terrain.CityStartScore != 0 {
				return fmt.Errorf("city settlement score requires an explicit version")
			}
		}
		return nil
	}
	if movement.SettlementScoreVersion != CellSettlementScoreVersion || !movement.Configured || len(movement.Terrains) == 0 {
		return fmt.Errorf("unsupported/incomplete cell settlement score policy")
	}
	seen := make(map[string]bool, len(movement.Terrains))
	for _, terrain := range movement.Terrains {
		if terrain.ID == "" || seen[terrain.ID] {
			return fmt.Errorf("cell settlement terrain IDs are missing/duplicated")
		}
		seen[terrain.ID] = true
		for _, value := range []int{terrain.StartScore, terrain.RiverStartScore, terrain.CityStartScore} {
			if int64(value) < math.MinInt32 || int64(value) > math.MaxInt32 {
				return fmt.Errorf("cell settlement coefficient exceeds source integer range")
			}
		}
	}
	return nil
}

// CellSettlementScore is the released Cell::GetScore formula applied only to
// explicitly pinned static coefficients and caller-authorized observed flags.
// Legacy/incomplete pins and unsafe source sint32 sums are unavailable, not an
// invitation to guess city coefficients from yields or hidden canonical state.
func (movement RuntimeMovement) CellSettlementScore(terrainID string, hasCity, hasRiver, hasGood bool) (int64, bool) {
	if movement.SettlementScoreVersion != CellSettlementScoreVersion || !movement.Configured {
		return 0, false
	}
	terrain, known := movement.Terrain(terrainID)
	if !known {
		return 0, false
	}
	coefficients := []int{terrain.StartScore, terrain.RiverStartScore, terrain.CityStartScore}
	for _, value := range coefficients {
		if int64(value) < math.MinInt32 || int64(value) > math.MaxInt32 {
			return 0, false
		}
	}
	score := int64(terrain.StartScore)
	if hasCity {
		score += int64(terrain.CityStartScore)
	}
	if hasRiver {
		score += int64(terrain.RiverStartScore)
	}
	if hasGood {
		score += int64(terrain.StartScore)
	}
	if score < math.MinInt32 || score > math.MaxInt32 {
		return 0, false
	}
	return score, true
}
