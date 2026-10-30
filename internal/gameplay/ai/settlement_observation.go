package ai

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// ObserveSettlement produces only facts in the viewer projection/public rules.
// Last-seen flags remain explicit; missing coefficients/river/good/radius facts
// do not cause canonical lookups, invented yields or guessed city exclusions.
func ObserveSettlement(ctx context.Context, projection visibility.Projection, resolution int) (retail.SettlementObservation, error) {
	if ctx == nil {
		return retail.SettlementObservation{}, fmt.Errorf("settlement observation requires context")
	}
	if err := ctx.Err(); err != nil {
		return retail.SettlementObservation{}, err
	}
	if strings.TrimSpace(projection.ViewerPlayerID) == "" || projection.World == nil || projection.Rules == nil || projection.Rules.Movement == nil || !projection.Rules.Movement.Configured || len(projection.Tiles) > retail.MaxAnalysisGridCells || len(projection.Cities) > retail.MaxAnalysisGridCells-len(projection.Tiles) || len(projection.Rules.Movement.Terrains) > retail.MaxAnalysisGridCells {
		return retail.SettlementObservation{}, fmt.Errorf("settlement projection is incomplete/oversized")
	}
	world := projection.World
	frame := retail.SettlementObservation{Grid: retail.AnalysisGridConfig{Width: world.Width, Height: world.Height, Resolution: resolution, WrapX: world.WrapX, WrapY: world.WrapY}}
	if err := retail.ValidateAnalysisGridConfig(frame.Grid); err != nil {
		return retail.SettlementObservation{}, err
	}
	movement := *projection.Rules.Movement
	if movement.SettlementScoreVersion != "" && movement.SettlementScoreVersion != rules.CellSettlementScoreVersion {
		return retail.SettlementObservation{}, fmt.Errorf("unsupported settlement score policy")
	}
	if err := rules.ValidateCityTerritory(projection.Rules.CityTerritory); err != nil {
		return retail.SettlementObservation{}, err
	}
	movement.Terrains = append([]rules.RuntimeTerrain(nil), movement.Terrains...)
	sort.Slice(movement.Terrains, func(i, j int) bool { return movement.Terrains[i].ID < movement.Terrains[j].ID })
	for i, terrain := range movement.Terrains {
		if err := ctx.Err(); err != nil {
			return retail.SettlementObservation{}, err
		}
		if terrain.ID == "" || i > 0 && terrain.ID == movement.Terrains[i-1].ID {
			return retail.SettlementObservation{}, fmt.Errorf("invalid settlement public terrain table")
		}
	}
	tiles := make(map[string]visibility.TileProjection, len(projection.Tiles))
	points := make(map[[2]int]bool, len(projection.Tiles))
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return retail.SettlementObservation{}, err
		}
		x, xok := observerCoordinate(tile.X, world.MinX, world.Width)
		y, yok := observerCoordinate(tile.Y, world.MinY, world.Height)
		point := [2]int{x, y}
		if strings.TrimSpace(tile.ID) == "" || !xok || !yok || points[point] {
			return retail.SettlementObservation{}, fmt.Errorf("invalid/duplicate settlement tile")
		}
		if _, duplicate := tiles[tile.ID]; duplicate {
			return retail.SettlementObservation{}, fmt.Errorf("duplicate settlement tile ID")
		}
		points[point] = true
		tiles[tile.ID] = tile
	}
	cityAt := make(map[string]bool, len(projection.Cities))
	cityIDs := make(map[string]bool, len(projection.Cities))
	for _, city := range projection.Cities {
		if err := ctx.Err(); err != nil {
			return retail.SettlementObservation{}, err
		}
		tile, known := tiles[city.TileID]
		if strings.TrimSpace(city.ID) == "" || city.OwnerID == "" || cityIDs[city.ID] || cityAt[city.TileID] || !known || city.Stale != tile.Stale {
			return retail.SettlementObservation{}, fmt.Errorf("invalid/inconsistent observed settlement city")
		}
		cityIDs[city.ID] = true
		cityAt[city.TileID] = true
		x, _ := observerCoordinate(tile.X, world.MinX, world.Width)
		y, _ := observerCoordinate(tile.Y, world.MinY, world.Height)
		fact := retail.SettlementObservedCity{ID: city.ID, X: x, Y: y, Stale: city.Stale}
		if projection.Rules.CityTerritory != nil && city.Population > 0 {
			size := projection.Rules.CityTerritory.SizeForPopulation(city.Population)
			radius := size.IntRadius
			fact.InfluenceRadius = &radius
		}
		frame.Cities = append(frame.Cities, fact)
	}
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return retail.SettlementObservation{}, err
		}
		x, _ := observerCoordinate(tile.X, world.MinX, world.Width)
		y, _ := observerCoordinate(tile.Y, world.MinY, world.Height)
		cell := retail.SettlementObservedCell{ID: tile.ID, X: x, Y: y, Stale: tile.Stale}
		if terrain, known := movement.Terrain(tile.Terrain); known {
			land, water := false, false
			for _, domain := range terrain.Domains {
				switch domain {
				case "land":
					land = true
				case "sea":
					water = true
				}
			}
			cell.Land, cell.LandKnown = land, land != water
		}
		if tile.River != nil && tile.GoodID != nil {
			if score, known := movement.CellSettlementScore(tile.Terrain, cityAt[tile.ID], *tile.River, *tile.GoodID != ""); known {
				cell.Score = &score
			}
		}
		frame.Cells = append(frame.Cells, cell)
	}
	return frame, nil
}
