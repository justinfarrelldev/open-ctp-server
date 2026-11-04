package visibility

// Exact pre-optimization functions from ef11b84300952fe2edfca5038913e763ebf007fd. Rename only; do not update from optimized loops.
import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// publicWorksTerrainActions original function SHA256 7cc2551de75b2c13d1b8287bc992499d34c639d4f99fbe02ea9aff63f615c97a
func frozenOriginalPublicWorksTerrainActions(projection Projection, playerID string) []ActionProjection {
	if projection.Diplomacy == nil || projection.Rules == nil || projection.Diplomacy.PublicWorks < 1 || len(projection.Rules.TerrainImprovements) == 0 {
		return nil
	}
	tiles := projectedTiles(projection)
	actions := make([]ActionProjection, 0)
	seen := make(map[string]bool)
	for _, city := range projection.Cities {
		if city.OwnerID != playerID || city.TileID == "" || city.Stale {
			continue
		}
		cityTile, ok := tiles[city.TileID]
		if !ok || cityTile.Stale {
			continue
		}
		for _, tile := range projection.Tiles {
			if tile.Stale || tile.ID == "" || (tile.ID != city.TileID && !projection.adjacent(cityTile, tile)) {
				continue
			}
			for _, improvement := range orderedTerrainImprovements(*projection.Rules) {
				if terrainImprovementBlockedByAdvance(projection, improvement) || terrainImprovementBlockedByTerrain(improvement, tile.Terrain) || terrainImprovementBlockedByOverlay(*projection.Rules, improvement, tile) {
					continue
				}
				effective := projectedEffectiveTerrainImprovement(*projection.Rules, improvement, tile.Terrain)
				if effective.PublicWorksCost < 1 || effective.BuildTurns < 1 || projection.Diplomacy.PublicWorks < effective.PublicWorksCost {
					continue
				}
				key := tile.ID + "\x00" + improvement.ID
				if seen[key] {
					break
				}
				seen[key] = true
				actions = append(actions, action(engine.CommandBuildImprovement, "build-improvement", city.ID, tile.ID, map[string]string{"tile_id": tile.ID, "improvement_id": improvement.ID}, []string{"tile_id", "improvement_id"}))
				break
			}
		}
	}
	return actions
}

// createParkActions original function SHA256 5397956ed921d017395f4387bfeb2528edb97cf32023a2cb05ad52bb81f3dcd5
func frozenOriginalCreateParkActions(projection Projection, tiles map[string]TileProjection, unit UnitProjection) []ActionProjection {
	if unit.TileID == "" || unit.Movement < 1 || !hasEffect(unit.Effects, engine.EffectSpecialCreatePark) {
		return nil
	}
	origin, ok := tiles[unit.TileID]
	if !ok {
		return nil
	}
	actions := make([]ActionProjection, 0)
	for _, tile := range projection.Tiles {
		if tile.Stale || tile.Pollution <= 0 || projection.tileDistance(origin, tile) > 1 {
			continue
		}
		actions = append(actions, action(engine.CommandCreatePark, "create-park", unit.ID, tile.ID, map[string]string{"unit_id": unit.ID, "tile_id": tile.ID}, []string{"unit_id", "tile_id"}))
	}
	return actions
}

// disembarkActions original function SHA256 5e3c78c5a8385997ee231a03a252602f05250fceeece81a06e92f58269d83c00
func frozenOriginalDisembarkActions(projection Projection, tiles map[string]TileProjection, units map[string]UnitProjection, unit UnitProjection) []ActionProjection {
	transport, ok := units[unit.TransportID]
	origin, tileOK := tiles[transport.TileID]
	if !ok || !tileOK || !engine.HasMovementAllowance(unit.Movement, unit.FirstMove) || unit.Domain == "" {
		return nil
	}
	actions := make([]ActionProjection, 0)
	for _, tile := range projection.Tiles {
		if tile.Stale || tile.Planning == nil || !tile.Planning.Accessible || tile.Planning.EnemyZOC || !projectedCanEnter(projection, unit, tile) || !projectedStepAffordable(projection, unit, tile.Planning.Cost, nil) || !projection.adjacent(origin, tile) {
			continue
		}
		actions = append(actions, action(engine.CommandDisembark, "disembark", unit.ID, tile.ID, map[string]string{"unit_id": unit.ID, "tile_id": tile.ID}, []string{"unit_id", "tile_id"}))
	}
	return actions
}

// terrainActions original function SHA256 6637f179b01e7fff18b6f937219f97c8911c1ac6a9e7e07371e1badf3c2836d1
func frozenOriginalTerrainActions(projection Projection, tiles map[string]TileProjection, unit UnitProjection) []ActionProjection {
	if unit.TileID == "" || unit.Movement < 1 || projection.Diplomacy == nil || !hasEffect(unit.Effects, engine.EffectSpecialTerraform) {
		return nil
	}
	origin, ok := tiles[unit.TileID]
	if !ok {
		return nil
	}
	actions := make([]ActionProjection, 0)
	terraformCost, terraformTurns := effectValue(unit.Effects, engine.EffectSpecialTerraform), effectValue(unit.Effects, engine.EffectSpecialTerraformTurns)
	for _, tile := range projection.Tiles {
		if tile.Stale || !projection.adjacent(origin, tile) || tileHasPendingOverlay(tile) {
			continue
		}
		if tile.Terrain == engine.TerrainForest && terraformCost > 0 && terraformTurns > 0 && projection.Diplomacy.PublicWorks >= terraformCost {
			actions = append(actions, action(engine.CommandTerraform, "terraform", unit.ID, tile.ID, map[string]string{"unit_id": unit.ID, "tile_id": tile.ID, "target_terrain": engine.TerrainPlains}, []string{"unit_id", "tile_id", "target_terrain"}))
		}
		if projection.Rules != nil {
			for _, improvement := range orderedTerrainImprovements(*projection.Rules) {
				if terrainImprovementBlockedByAdvance(projection, improvement) || terrainImprovementBlockedByTerrain(improvement, tile.Terrain) || terrainImprovementBlockedByOverlay(*projection.Rules, improvement, tile) {
					continue
				}
				effective := projectedEffectiveTerrainImprovement(*projection.Rules, improvement, tile.Terrain)
				if effective.PublicWorksCost < 1 || effective.BuildTurns < 1 || projection.Diplomacy.PublicWorks < effective.PublicWorksCost {
					continue
				}
				actions = append(actions, action(engine.CommandBuildImprovement, "build-improvement", unit.ID, tile.ID, map[string]string{"unit_id": unit.ID, "tile_id": tile.ID, "improvement_id": improvement.ID}, []string{"unit_id", "tile_id", "improvement_id"}))
				break
			}
		}
	}
	return actions
}
