package game

import (
	"fmt"
	"math"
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

// The selected native adapter uses the declared rectangular world and actual
// shared score inputs. Its location compensation is not a controller grant.
func nativeStartingUnitCounts(snapshot world.WorldSnapshot, runtime rules.RuntimeRules, players []GamePlayer) (map[int64]int, error) {
	policy := runtime.NativeDifficultyPolicy
	if policy == nil {
		// Historical native pins did not select this policy.
		return retailStartingUnitCounts(snapshot, runtime, players), nil
	}
	difficulty := runtime.DifficultyEffects()
	if policy.Version != rules.NativeNoCheatDifficultyVersion || difficulty == nil || difficulty.ControllerPolicy != rules.ControllerNeutralDifficultyV1 {
		return nil, fmt.Errorf("native starting difficulty source unavailable")
	}
	if snapshot.GeneratorVersion != world.RetailSettingsGeneratorVersion {
		return nil, fmt.Errorf("native starting difficulty requires a retail world")
	}
	counts := make(map[int64]int, len(players))
	if snapshot.Config.StartingSettlers != 1 {
		for _, player := range players {
			counts[player.AccountID] = max(1, snapshot.Config.StartingSettlers)
		}
		return counts, nil
	}
	connectivity, err := rules.PrepareNativeConnectivity(runtime.NativeConnectivity)
	if err != nil {
		return nil, err
	}
	if connectivity == nil {
		return nil, fmt.Errorf("native starting terrain movement source unavailable")
	}
	width, height := 0, 0
	tiles := make(map[[2]int]world.WorldTile, len(snapshot.Tiles))
	for _, tile := range snapshot.Tiles {
		key := [2]int{tile.X, tile.Y}
		if _, exists := tiles[key]; exists || tile.X < 0 || tile.Y < 0 || tile.X >= math.MaxInt || tile.Y >= math.MaxInt {
			return nil, fmt.Errorf("ambiguous native starting world tile")
		}
		tiles[key] = tile
		width, height = max(width, tile.X+1), max(height, tile.Y+1)
	}
	shape := snapshot.Config.MapShape
	if shape == "" {
		shape = topology.Flat
	}
	geometry, err := topology.New(shape, width, height)
	if err != nil {
		return nil, err
	}
	if len(tiles)%height != 0 || width != len(tiles)/height {
		return nil, fmt.Errorf("native starting world is missing tiles")
	}
	spawns := make(map[int64]world.PlayerSpawn, len(snapshot.Spawns))
	for _, spawn := range snapshot.Spawns {
		if _, exists := spawns[spawn.AccountID]; exists {
			return nil, fmt.Errorf("duplicate native starting spawn for account %d", spawn.AccountID)
		}
		spawns[spawn.AccountID] = spawn
	}
	for _, player := range players {
		spawn, ok := spawns[player.AccountID]
		if !ok || spawn.X < 0 || spawn.X >= geometry.Width || spawn.Y < 0 || spawn.Y >= geometry.Height {
			return nil, fmt.Errorf("native starting spawn unavailable for account %d", player.AccountID)
		}
		score, err := nativeStartingLocationScore(geometry, tiles, spawn, runtime, connectivity)
		if err != nil {
			return nil, err
		}
		counts[player.AccountID] = 1
		if score < int64(difficulty.ExtraSettlerThreshold) {
			counts[player.AccountID]++
		}
	}
	return counts, nil
}

func nativeStartingLocationScore(geometry topology.Grid, tiles map[[2]int]world.WorldTile, spawn world.PlayerSpawn, runtime rules.RuntimeRules, connectivity *rules.PreparedNativeConnectivity) (int64, error) {
	counted := map[string]int{}
	var score int64
	for dx := -2; dx <= 2; dx++ {
		for dy := -2; dy <= 2; dy++ {
			if (dx == -2 || dx == 2) && (dy == -2 || dy == 2) {
				continue
			}
			x, y, ok := geometry.Normalize(spawn.X+dx, spawn.Y+dy)
			if !ok {
				continue
			}
			tile := tiles[[2]int{x, y}]
			terrainID := engineTerrainForRuntime(tile.Terrain, runtime)
			cell, known := connectivity.Cell(terrainID, nil)
			if !known {
				return 0, fmt.Errorf("native starting score terrain %q unavailable", tile.Terrain)
			}
			if counted[terrainID] >= runtime.NativeDifficultyPolicy.MaxSameTiles && !tile.River && tile.GoodID == "" {
				continue
			}
			counted[terrainID]++
			// World::EnvIsLand checks the raw Land bit, not the
			// collapsed movement domain that also contains Mountain.
			if cell.Movement&rules.NativeMoveLand == 0 {
				continue
			}
			part, known := runtime.Movement.CellSettlementScore(terrainID, false, tile.River, tile.GoodID != "")
			if !known {
				return 0, fmt.Errorf("native starting cell score unavailable")
			}
			score += part
		}
	}
	if score < math.MinInt32 || score > math.MaxInt32 {
		return 0, fmt.Errorf("native starting location score exceeds source integer range")
	}
	return score, nil
}
