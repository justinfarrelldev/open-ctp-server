package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"sort"
)

// InstallationProjection is a complete OWN current-object fact, independent of
// sight. It does not expose the surrounding hidden terrain/inspection or any
// foreign installation identity. Actual effective Airport is known, including
// false; a pending installation is not thereby a usable refuel facility.
type InstallationProjection struct {
	ID            string `json:"id"`
	TileID        string `json:"tile_id"`
	ImprovementID string `json:"improvement_id,omitempty"`
	Remaining     int    `json:"remaining,omitempty"`
	PositionKnown bool   `json:"position_known"`
	X             int    `json:"x"`
	Y             int    `json:"y"`
	Airport       bool   `json:"airport"`
}

func projectInstallations(state engine.State, playerID string) []InstallationProjection {
	var result []InstallationProjection
	positions := make(map[string]*engine.Tile)
	for _, overlay := range state.Overlays {
		if overlay.OwnerID != playerID || overlay.Kind != "improvement" {
			continue
		}
		result = append(result, InstallationProjection{ID: overlay.ID, TileID: overlay.TileID, ImprovementID: overlay.ImprovementID, Remaining: overlay.Remaining, Airport: overlay.Airport})
		positions[overlay.TileID] = nil
	}
	if len(result) == 0 {
		return nil
	}
	// Keep storage proportional to owned objects, not the full/foreign world.
	for index := range state.Tiles {
		tile := &state.Tiles[index]
		if _, wanted := positions[tile.ID]; wanted {
			positions[tile.ID] = tile
		}
	}
	for index := range result {
		if tile := positions[result[index].TileID]; tile != nil {
			result[index].PositionKnown = true
			result[index].X = tile.X
			result[index].Y = tile.Y
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
