package engine

import (
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeCurrentOverlayEffect(runtime *rules.RuntimeRules, overlay TileOverlay, terrainID string) (rules.NativePublicWorksEffect, bool, error) {
	if runtime == nil {
		return rules.NativePublicWorksEffect{}, false, ErrNativeEconomyUnavailable
	}
	if _, known := runtime.TerrainImprovement(overlay.ImprovementID); !known {
		return rules.NativePublicWorksEffect{}, false, ErrNativeEconomyUnavailable
	}
	effect, applicable, err := currentNativeImprovementEffect(runtime, overlay.ImprovementID, terrainID)
	if err != nil {
		return rules.NativePublicWorksEffect{}, false, ErrNativeEconomyUnavailable
	}
	return effect, applicable, nil
}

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
	if i.runtime.NativeCellObjectsVersion == rules.NativeCellObjectsVersion {
		objects, err := nativeCellDBObjectsPrepared(i.state, i.runtime, tile)
		if err != nil {
			return Yield{}, err
		}
		for n := len(objects) - 1; n >= 0; n-- {
			object := objects[n]
			if object.Kind != NativeCellObjectDBImprovement {
				continue
			}
			effect, applicable, err := currentNativeImprovementEffect(i.runtime, object.ID, terrainID)
			if err != nil {
				return Yield{}, err
			}
			if applicable {
				food += int64(effect.Food)
				production += int64(effect.Production)
				gold += int64(effect.Gold)
			}
		}
	} else {
		for _, overlay := range i.overlays[tile.ID] {
			if nativeWorldEcologyEnabled(i.runtime) {
				effect, applicable, err := nativeCurrentOverlayEffect(i.runtime, overlay, terrainID)
				if err != nil {
					return Yield{}, err
				}
				if applicable {
					food += int64(effect.Food)
					production += int64(effect.Production)
					gold += int64(effect.Gold)
				}
				continue
			}
			for _, value := range []int{overlay.YieldFood, overlay.YieldProduction, overlay.YieldGold} {
				if _, err := nativeInt(float64(value)); err != nil {
					return Yield{}, err
				}
			}
			food += int64(overlay.YieldFood)
			production += int64(overlay.YieldProduction)
			gold += int64(overlay.YieldGold)
		}
	}
	var err error
	result := Yield{Food: nativeStep(float64(food), &err), Production: nativeStep(float64(production), &err), Gold: nativeStep(float64(gold), &err)}
	return result, err
}
