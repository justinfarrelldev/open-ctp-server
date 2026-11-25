package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Released Cell::{GetFood,GetShields,GetGold}FromTerrain adds base, city and
// river, then Get*Produced adds completed improvement contributions. Zero is a
// real pinned yield, never permission to invent a legacy terrain default.
func additiveTerrainTileYield(state State, tile Tile, runtime *rules.RuntimeRules, city bool) (Yield, error) {
	if runtime.Movement.CityCenterYieldVersion != rules.AdditiveCityCenterYieldVersion {
		return Yield{}, fmt.Errorf("unsupported city-center yield version")
	}
	terrain, known := runtime.Movement.Terrain(effectiveTerrainAtTile(state, tile))
	if !known {
		return Yield{}, fmt.Errorf("source terrain yield unavailable")
	}
	var result Yield
	add := func(food, production, gold int) error {
		for _, pair := range [][2]int{{result.Food, food}, {result.Production, production}, {result.Gold, gold}} {
			if pair[1] < math.MinInt32 || pair[1] > math.MaxInt32 || int64(pair[0])+int64(pair[1]) < math.MinInt32 || int64(pair[0])+int64(pair[1]) > math.MaxInt32 {
				return fmt.Errorf("source terrain yield overflow")
			}
		}
		result.Food += food
		result.Production += production
		result.Gold += gold
		return nil
	}
	if err := add(terrain.Food, terrain.Production, terrain.Gold); err != nil {
		return Yield{}, err
	}
	if city {
		if err := add(terrain.CityFood, terrain.CityProduction, terrain.CityGold); err != nil {
			return Yield{}, err
		}
	}
	if tile.River {
		if err := add(terrain.RiverFood, terrain.RiverProduction, terrain.RiverGold); err != nil {
			return Yield{}, err
		}
	}
	for _, overlay := range state.Overlays {
		if overlay.TileID == tile.ID && overlay.Kind == "improvement" && overlay.Remaining == 0 {
			if err := add(overlay.YieldFood, overlay.YieldProduction, overlay.YieldGold); err != nil {
				return Yield{}, err
			}
		}
	}
	return result, nil
}
