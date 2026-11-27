package engine

import (
	"errors"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// VisiblePlanningMovement preserves the display projector's ordered checks for
// a CURRENT visible tile. Domains belong to the supplied static movement model.
func (i *Inspector) VisiblePlanningMovement(movement *rules.RuntimeMovement, cells *SourceMovementCellReader, tile Tile) (domains []string, cost int, source *rules.SourceMovementCell, err error) {
	terrain, known := movement.Terrain(i.EffectiveTerrain(tile.ID))
	if !known {
		return nil, 0, nil, errors.New("visible tile terrain is unavailable to the runtime movement model")
	}
	c := i.MovementCost(tile.ID)
	if c == nil {
		return nil, 0, nil, errors.New("visible movement cost is unavailable")
	}
	source, err = cells.Cell(tile)
	return terrain.Domains, *c, source, err
}

// CurrentPlanningCellsAvailable checks the fallible movement/connection reads
// without projecting actions, accessible domains, routes or enemy ZOC. Rows
// and sight must come from this actor's current ObserverTileRows. The private
// rule graph stays inside this inspector and no tile facts escape the check.
func (i *Inspector) CurrentPlanningCellsAvailable(actor string, visible map[string]bool, rows []int) bool {
	if !i.UsesNativeCellConnectivity() || i.runtime.ContentHash != i.state.Rules.ContentHash || !i.runtime.Movement.Configured {
		return false
	}
	cells, err := PrepareSourceMovementCells(i.state, i.runtime, actor)
	if err != nil {
		return false
	}
	for _, n := range rows {
		if n < 0 || n >= len(i.state.Tiles) {
			return false
		}
		cell := i.state.Tiles[n]
		if !visible[cell.ID] {
			continue
		}
		if _, _, _, err := i.VisiblePlanningMovement(&i.runtime.Movement, cells, cell); err != nil {
			return false
		}
		if _, err := i.CurrentNativeConnectivity(cell.ID); err != nil {
			return false
		}
	}
	return true
}
