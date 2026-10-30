package engine

import "fmt"

// Cell::{GetFoodProduced,GetShieldsProduced,GetGoldProduced}: city and river
// environments ADD to EnvBase. The legacy city display helper replaces EnvBase
// and falls back on all-zero yields; neither behavior is a native cell rule.
func (i *NativeEconomicInspector) cellYield(tile Tile, center bool) (Yield, error) {
	terrainID := tile.Terrain
	if effective, known := i.effectiveTerrain[tile.ID]; known {
		terrainID = effective
	}
	terrain, ok := i.runtime.Movement.Terrain(terrainID)
	if !ok {
		return Yield{}, fmt.Errorf("native cell terrain unavailable")
	}
	for _, value := range []int{terrain.Food, terrain.Production, terrain.Gold, terrain.CityFood, terrain.CityProduction, terrain.CityGold, terrain.RiverFood, terrain.RiverProduction, terrain.RiverGold} {
		if _, err := nativeInt(float64(value)); err != nil {
			return Yield{}, err
		}
	}
	food, production, gold := int64(terrain.Food), int64(terrain.Production), int64(terrain.Gold)
	if center {
		food += int64(terrain.CityFood)
		production += int64(terrain.CityProduction)
		gold += int64(terrain.CityGold)
	}
	if tile.River {
		food += int64(terrain.RiverFood)
		production += int64(terrain.RiverProduction)
		gold += int64(terrain.RiverGold)
	}
	for _, overlay := range i.overlays[tile.ID] {
		for _, value := range []int{overlay.YieldFood, overlay.YieldProduction, overlay.YieldGold} {
			if _, err := nativeInt(float64(value)); err != nil {
				return Yield{}, err
			}
		}
		food += int64(overlay.YieldFood)
		production += int64(overlay.YieldProduction)
		gold += int64(overlay.YieldGold)
	}
	var err error
	result := Yield{Food: nativeStep(float64(food), &err), Production: nativeStep(float64(production), &err), Gold: nativeStep(float64(gold), &err)}
	return result, err
}
