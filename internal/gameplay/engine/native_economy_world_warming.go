package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func (g *nativeWorldGrid) mountain(index int) bool {
	terrain, _ := g.runtime.Movement.Terrain(g.state.Tiles[index].Terrain)
	return terrain.Allows("mountain")
}
func (g *nativeWorldGrid) land(index int) bool {
	terrain, _ := g.runtime.Movement.Terrain(g.state.Tiles[index].Terrain)
	return terrain.Allows(DomainLand)
}
func (g *nativeWorldGrid) nextToWater(index int, diagonal bool) bool {
	tile := g.state.Tiles[index]
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 || !diagonal && dx != 0 && dy != 0 {
				continue
			}
			point, valid := g.state.coordinate(tile.X+dx, tile.Y+dy)
			if !valid {
				continue
			}
			if other, known := g.indices[point]; known && g.water(other) {
				return true
			}
		}
	}
	return false
}
func (g *nativeWorldGrid) shallow(index int) error {
	if _, known := g.runtime.Movement.Terrain("TERRAIN_WATER_SHALLOW"); !known {
		return ErrNativeEconomyUnavailable
	}
	g.state.Tiles[index].Terrain = "TERRAIN_WATER_SHALLOW"
	g.state.Tiles[index].River = false
	return nil
}

// Actual native flooding cannot invent a canonical cell-unit insertion order.
// The shared physical-order/removal hook is supplied by the lifecycle lane.
// Until that dependency arrives, affected nonempty cells fail closed atomically.
func (g *nativeWorldGrid) floodOccupants(index int) error {
	tileID := g.state.Tiles[index].ID
	if g.occupiedTiles[tileID] {
		return fmt.Errorf("native flood requires actual physical cell-unit order")
	}
	for _, city := range append([]City(nil), g.state.Cities...) {
		if city.TileID == tileID {
			removeCityByID(g.state, city.ID)
		}
	}
	removeOverlaysOnTile(g.state, tileID)
	return nil
}
func (g *nativeWorldGrid) warmingPhase(ctx context.Context, phase int) ([]bool, error) {
	if phase < 0 {
		return nil, fmt.Errorf("invalid native warming phase")
	}
	profile := g.runtime.NativeEconomy.WorldEcology
	flood := make([]bool, len(g.state.Tiles))
	for y := 0; y < g.height; y++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for x := 0; x < g.width; x++ {
			n := g.indices[[2]int{x, y}]
			tile := &g.state.Tiles[n]
			if phase == 0 {
				if tile.Terrain == "TERRAIN_SWAMP" {
					if err := g.shallow(n); err != nil {
						return nil, err
					}
				}
				continue
			}
			if g.water(n) {
				continue
			}
			// AI076: source leaves this double uninitialized/stale between cells.
			base := 0.0
			if g.nextToWater(n, true) && !g.mountain(n) {
				base = profile.NextToOceanBonus
			}
			if g.state.RetailRNG == nil {
				return nil, fmt.Errorf("native warming requires actual global RNG")
			}
			roll := float64(g.state.RetailRNG.Raw()) * (1.0 / 1000000000.0)
			original := tile.Terrain
			target := original
			lastChance := 999.0
			for _, transition := range profile.Warming {
				if transition.From == original && transition.Probability < lastChance && roll < transition.Probability+base {
					lastChance = transition.Probability
					target = transition.To
				}
			}
			terrain, known := g.runtime.Movement.Terrain(target)
			if !known {
				return nil, ErrNativeEconomyUnavailable
			}
			if target == "TERRAIN_WATER_SHALLOW" {
				flood[n] = true
				continue
			}
			if terrain.Allows(DomainSea) {
				target = "TERRAIN_WATER_SHALLOW"
				flood[n] = true
			}
			tile.Terrain = target
			if target == "TERRAIN_WATER_SHALLOW" && target != original {
				if err := g.floodOccupants(n); err != nil {
					return nil, err
				}
			}
		}
	}
	if phase != 0 {
		for x := 0; x < g.width; x++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for y := 0; y < g.height; y++ {
				n := g.indices[[2]int{x, y}]
				if g.land(n) && !g.mountain(n) && g.nextToWater(n, false) {
					if g.state.RetailRNG == nil {
						return nil, fmt.Errorf("native coastal flood requires actual global RNG")
					}
					if g.state.RetailRNG.Next(100) < int(profile.FloodCoastChance*100) {
						flood[n] = true
					}
				}
			}
		}
	}
	return flood, nil
}

// AI081: source FloodArmies tests raw Sea only despite the shallow result.
// Air is NOT granted immunity by a generic CanEnter fallback.
func nativeFloodWaterSurvivor(runtime *rules.RuntimeRules, unit Unit) (bool, error) {
	definition, known := runtime.Unit(unit.TypeID)
	if !known || definition.Mobility == nil {
		return false, ErrNativeEconomyUnavailable
	}
	if err := rules.ValidateRuntimeUnitMobility(definition.Mobility); err != nil {
		return false, err
	}
	return definition.Mobility.Movement&(rules.NativeMoveSea|rules.NativeMoveShallowWater) != 0, nil
}
func (g *nativeWorldGrid) cleanupRivers(ctx context.Context) error {
	for x := 0; x < g.width; x++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for y := 0; y < g.height; y++ {
			n := g.indices[[2]int{x, y}]
			if !g.state.Tiles[n].River {
				continue
			}
			surrounded := true
			nextRiver := false
			for _, other := range g.neighbors(n) {
				surrounded = surrounded && g.water(other)
				nextRiver = nextRiver || g.state.Tiles[other].River
			}
			if surrounded || !nextRiver {
				g.state.Tiles[n].River = false
			}
		}
	}
	return nil
}

// Source FlatToIso parity projects its four candidate neighbors to N,W,E,S
// under the already-declared server RECT geometry. Canonical topology wraps,
// not raw skew MapPoint wrapping, governs this explicitly adapted graph.
func (g *nativeWorldGrid) riverNeighbors(index int) []int {
	tile := g.state.Tiles[index]
	out := []int{}
	for _, delta := range [][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}} {
		point, valid := g.state.coordinate(tile.X+delta[0], tile.Y+delta[1])
		if !valid {
			continue
		}
		if n, known := g.indices[point]; known {
			out = append(out, n)
		}
	}
	return out
}
func (g *nativeWorldGrid) riverHead(ctx context.Context, heights []int8, startX, startY, endX, endY int) (int, bool, error) {
	if len(heights) != len(g.state.Tiles) || startX < 0 || startY < 0 || endX > g.width || endY > g.height || endX < startX || endY < startY {
		return 0, false, fmt.Errorf("invalid native river head rectangle")
	}
	best := -1
	highest := -1000
	for x := startX; x < endX; x++ {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		for y := startY; y < endY; y++ { // AI080 reset the source inner Y search for EACH X.
			n := g.indices[[2]int{x, y}]
			if int(heights[n]) <= highest || g.nextToWater(n, true) || !g.land(n) || g.state.Tiles[n].River {
				continue
			}
			best = n
			highest = int(heights[n])
		}
	}
	return best, best >= 0, nil
}
func (g *nativeWorldGrid) regenerateRivers(ctx context.Context) error {
	if g.state.RetailRNG == nil {
		return fmt.Errorf("native river regeneration requires actual global RNG")
	}
	heights := make([]int8, len(g.state.Tiles))
	profile := g.runtime.NativeEconomy.WorldEcology
	for x := 0; x < g.width; x++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for y := 0; y < g.height; y++ {
			n := g.indices[[2]int{x, y}]
			tile := &g.state.Tiles[n]
			tile.River = false
			base := 0
			switch tile.Terrain {
			case "TERRAIN_FOREST", "TERRAIN_PLAINS", "TERRAIN_TUNDRA", "TERRAIN_GLACIER", "TERRAIN_GRASSLAND", "TERRAIN_DESERT", "TERRAIN_SWAMP", "TERRAIN_JUNGLE", "TERRAIN_DEAD":
			case "TERRAIN_WATER_SHALLOW", "TERRAIN_WATER_DEEP", "TERRAIN_WATER_VOLCANO", "TERRAIN_WATER_BEACH", "TERRAIN_WATER_SHELF", "TERRAIN_WATER_TRENCH", "TERRAIN_WATER_RIFT":
			case "TERRAIN_HILL", "TERRAIN_BROWN_HILL", "TERRAIN_WHITE_HILL":
				base = 50
			case "TERRAIN_MOUNTAIN", "TERRAIN_BROWN_MOUNTAIN", "TERRAIN_WHITE_MOUNTAIN":
				base = 100
			default:
				return fmt.Errorf("native river terrain height unsupported")
			}
			if g.water(n) {
				heights[n] = -50
			} else {
				heights[n] = int8(base + g.state.RetailRNG.Next(40) - 20)
			}
			// Source wetmap gets one Next(10)-5 per cell although NewGenerateRivers
			// never reads wetmap. Preserve the genuine shared generator chronology.
			_ = g.state.RetailRNG.Next(10)
		}
	}
	cellWidth, cellHeight := profile.RiverCellWidth, profile.RiverCellHeight
	if cellWidth <= 0 || cellHeight <= 0 {
		return fmt.Errorf("invalid native river partitions")
	}
	width, height := g.width/cellWidth, g.height/cellHeight
	if width == 0 || height == 0 {
		return nil
	}
	for column := 0; column < cellWidth; column++ {
		for row := 0; row < cellHeight; row++ {
			head, known, err := g.riverHead(ctx, heights, column*width, row*height, (column+1)*width, (row+1)*height)
			if err != nil {
				return err
			}
			if !known {
				continue
			}
			g.state.Tiles[head].River = true
			current := head
			visited := map[int]bool{}
			for {
				if err := ctx.Err(); err != nil {
					return err
				}
				lowest := math.MaxInt32
				target := -1
				for _, candidate := range g.riverNeighbors(current) {
					if visited[candidate] {
						continue
					}
					touchesOld := false
					for _, neighbor := range g.riverNeighbors(candidate) {
						if neighbor != current && visited[neighbor] {
							touchesOld = true
							break
						}
					}
					if touchesOld || int(heights[candidate]) > lowest {
						continue
					}
					lowest = int(heights[candidate])
					target = candidate
				}
				if target < 0 {
					if _, known := g.runtime.Movement.Terrain("TERRAIN_WATER_BEACH"); !known {
						return ErrNativeEconomyUnavailable
					}
					g.state.Tiles[current].Terrain = "TERRAIN_WATER_BEACH"
					break
				}
				visited[target] = true
				atMouth := g.state.Tiles[target].Terrain == "TERRAIN_WATER_BEACH" || g.state.Tiles[target].River
				g.state.Tiles[target].River = true
				current = target
				if atMouth {
					break
				}
			}
		}
	}
	return g.cleanupRivers(ctx)
}
func applyNativeGlobalWarming(ctx context.Context, state *State, runtime *rules.RuntimeRules, phase int) error {
	g, err := newNativeWorldGrid(ctx, state, runtime)
	if err != nil {
		return err
	}
	if err := g.removeBeaches(); err != nil {
		return err
	}
	flood, err := g.warmingPhase(ctx, phase)
	if err != nil {
		return err
	}
	for y := 0; y < g.height; y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := 0; x < g.width; x++ {
			n := g.indices[[2]int{x, y}]
			if flood[n] && !g.water(n) {
				if err := g.floodOccupants(n); err != nil {
					return err
				}
				if err := g.shallow(n); err != nil {
					return err
				}
			}
		}
	}
	if err := g.cleanupRivers(ctx); err != nil {
		return err
	}
	if err := g.makeBeaches(ctx); err != nil {
		return err
	}
	if err := g.regenerateRivers(ctx); err != nil {
		return err
	}
	if err := g.makeBeaches(ctx); err != nil {
		return err
	}
	// Final actual stack/city pass must use source physical movement/order,
	// supplied by the same ordinary lifecycle lane, not sorted IDs/AI memory.
	for _, unit := range state.Units {
		if unit.TransportID != "" || unit.InSpace {
			continue
		}
		index, known := g.indexForTileID(unit.TileID)
		if !known {
			return ErrNativeEconomyUnavailable
		}
		if g.water(index) {
			return fmt.Errorf("native warming final stack movement/order unavailable")
		}
	}
	for _, city := range append([]City(nil), state.Cities...) {
		index, known := g.indexForTileID(city.TileID)
		if !known {
			return ErrNativeEconomyUnavailable
		}
		definition, known := runtime.Unit(city.TypeID)
		if !known || definition.Mobility == nil {
			return ErrNativeEconomyUnavailable
		}
		mask := definition.Mobility.Movement
		if g.water(index) && mask&rules.NativeMoveSea == 0 || !g.water(index) && mask&rules.NativeMoveLand == 0 {
			removeCityByID(state, city.ID)
		}
	}
	return nil
}
func (g *nativeWorldGrid) indexForTileID(id string) (int, bool) {
	index, known := g.tileIDs[id]
	return index, known
}
