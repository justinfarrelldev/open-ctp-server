package game

import (
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"github.com/justinfarrelldev/open-ctp-server/internal/world"
)

func retailStartingUnitCounts(snapshot world.WorldSnapshot, runtime rules.RuntimeRules, players []GamePlayer) map[int64]int {
	counts := make(map[int64]int, len(players))
	retail := snapshot.GeneratorVersion == world.RetailSettingsGeneratorVersion && runtime.Family == "retail"
	humans := 0
	for _, player := range players {
		if player.Controller != engine.ControllerAI {
			humans++
		}
	}
	difficulty := runtime.DifficultyEffects()
	neutralControllers := difficulty != nil && difficulty.ControllerPolicy == rules.ControllerNeutralDifficultyV1
	for _, player := range players {
		count := snapshot.Config.StartingSettlers
		if retail {
			count = max(1, count)
		}
		// The local-one-human setup uses gameinit.cpp's singleplayer conditions.
		// The new neutral policy applies the SAME location compensation to all
		// controllers, regardless of human count. Explicit counts still win.
		if retail && (humans == 1 || neutralControllers) && snapshot.Config.StartingSettlers == 1 {
			if d := difficulty; d != nil {
				count = 1
				if player.Controller == engine.ControllerAI && !neutralControllers {
					count = d.AIStartingUnits
				}
				for _, spawn := range snapshot.Spawns {
					if spawn.AccountID == player.AccountID && retailStartingLocationScore(snapshot, spawn, runtime) < d.ExtraSettlerThreshold {
						count++
						break
					}
				}
				count = max(1, count)
			}
		}
		counts[player.AccountID] = count
	}
	return counts
}

// wldgen.cpp::CalcRawScore/CalcCumScore and Cell::GetScore: the 21-cell radius-2
// square excludes four corners, counts at most four of each terrain, and lets
// rivers/resources bypass that cap. Resources add the base score a second time.
func retailStartingLocationScore(snapshot world.WorldSnapshot, spawn world.PlayerSpawn, runtime rules.RuntimeRules) int {
	width, height := 0, 0
	tiles := make(map[[2]int]world.WorldTile, len(snapshot.Tiles))
	for _, tile := range snapshot.Tiles {
		tiles[[2]int{tile.X, tile.Y}] = tile
		width = max(width, tile.X+1)
		height = max(height, tile.Y+1)
	}
	shape := snapshot.Config.MapShape
	if shape == "" {
		shape = topology.Flat
	}
	geometry, err := topology.New(shape, width, height)
	if err != nil {
		return 0
	}
	counted := map[string]int{}
	score := 0
	for dx := -2; dx <= 2; dx++ {
		for dy := -2; dy <= 2; dy++ {
			if (dx == -2 || dx == 2) && (dy == -2 || dy == 2) {
				continue
			}
			x, y, ok := geometry.Normalize(spawn.X+dx, spawn.Y+dy)
			if !ok {
				continue
			}
			tile, exists := tiles[[2]int{x, y}]
			if !exists {
				continue
			}
			if counted[tile.Terrain] >= 4 && !tile.River && tile.GoodID == "" {
				continue
			}
			counted[tile.Terrain]++
			if tile.Terrain == "ocean" || tile.Terrain == "shelf" || strings.HasPrefix(tile.Terrain, "water_") {
				continue
			}
			definition, ok := runtime.Movement.Terrain(engineTerrainForRuntime(tile.Terrain, runtime))
			if !ok {
				continue
			}
			score += definition.StartScore
			if tile.River {
				score += definition.RiverStartScore
			}
			if tile.GoodID != "" {
				score += definition.StartScore
			}
		}
	}
	return score
}
