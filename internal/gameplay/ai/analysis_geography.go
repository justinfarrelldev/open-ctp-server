package ai

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type ObservedGeographySnapshot struct {
	Grid                retail.AnalysisGridConfig
	Cells               []retail.AnalysisKnownCell
	UnclassifiedTileIDs []string
}

// ObserveAnalysisGeography classifies only projected known terrain using public
// rules. Unknown or ambiguous movement domains stay unknown; neither a global
// continent cache nor canonical hidden terrain is available to this producer.
func ObserveAnalysisGeography(ctx context.Context, projection visibility.Projection, resolution int) (ObservedGeographySnapshot, error) {
	if ctx == nil {
		return ObservedGeographySnapshot{}, fmt.Errorf("geography producer requires context")
	}
	if err := ctx.Err(); err != nil {
		return ObservedGeographySnapshot{}, err
	}
	if strings.TrimSpace(projection.ViewerPlayerID) == "" || projection.World == nil || projection.Rules == nil || projection.Rules.Movement == nil || !projection.Rules.Movement.Configured || len(projection.Tiles) > retail.MaxAnalysisGridCells || len(projection.Rules.Movement.Terrains) > retail.MaxAnalysisGridCells {
		return ObservedGeographySnapshot{}, fmt.Errorf("known geography projection is incomplete/oversized")
	}
	world := projection.World
	config := retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: resolution, WrapX: world.WrapX, WrapY: world.WrapY}
	if err := retail.ValidateAnalysisGridConfig(config); err != nil {
		return ObservedGeographySnapshot{}, err
	}
	type classification struct{ land, known bool }
	terrains := make(map[string]classification, len(projection.Rules.Movement.Terrains))
	for _, terrain := range projection.Rules.Movement.Terrains {
		if err := ctx.Err(); err != nil {
			return ObservedGeographySnapshot{}, err
		}
		if terrain.ID == "" {
			return ObservedGeographySnapshot{}, fmt.Errorf("invalid public terrain definition")
		}
		if _, exists := terrains[terrain.ID]; exists {
			return ObservedGeographySnapshot{}, fmt.Errorf("duplicate public terrain definition")
		}
		land, water := false, false
		for _, domain := range terrain.Domains {
			switch domain {
			case "land":
				land = true
			case "sea":
				water = true
			}
		}
		terrains[terrain.ID] = classification{land: land, known: land != water}
	}
	snapshot := ObservedGeographySnapshot{Grid: config}
	ids := make(map[string]bool, len(projection.Tiles))
	points := make(map[[2]int]bool, len(projection.Tiles))
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return ObservedGeographySnapshot{}, err
		}
		x, xok := observerCoordinate(tile.X, world.MinX, world.Width)
		y, yok := observerCoordinate(tile.Y, world.MinY, world.Height)
		point := [2]int{x, y}
		if strings.TrimSpace(tile.ID) == "" || ids[tile.ID] || !xok || !yok || points[point] {
			return ObservedGeographySnapshot{}, fmt.Errorf("invalid/duplicate known geography tile")
		}
		ids[tile.ID] = true
		points[point] = true
		terrain, exists := terrains[tile.Terrain]
		if !exists || !terrain.known {
			snapshot.UnclassifiedTileIDs = append(snapshot.UnclassifiedTileIDs, tile.ID)
			continue
		}
		cell := retail.AnalysisKnownCell{X: x, Y: y, Land: terrain.land, Stale: tile.Stale}
		if tile.OwnerID != nil {
			owner := *tile.OwnerID
			cell.OwnerID = &owner
		}
		snapshot.Cells = append(snapshot.Cells, cell)
	}
	sort.Strings(snapshot.UnclassifiedTileIDs)
	return snapshot, nil
}
