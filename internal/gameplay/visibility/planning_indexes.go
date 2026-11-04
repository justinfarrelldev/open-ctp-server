package visibility

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"

// Same detected foreign-source facts as the old sweep, but O(N+U+8E), not
// E*V*N. Only authorized planning cells are marked; no hidden live facts leak.
func markPlanningEnemyZOC(state engine.State, actor string, visible map[string]bool, planning map[string]*TilePlanning) {
	if len(planning) == 0 {
		return
	}
	sources := []string{}
	for _, unit := range state.Units {
		if unit.OwnerID != actor && unit.ZOC && unit.TransportID == "" && unitVisibleToPlayer(state, actor, visible, unit) {
			sources = append(sources, unit.TileID)
		}
	}
	if len(sources) == 0 {
		return
	}
	// Scalar handles, not full Tile copies. Do not allocate map indexes when
	// there are no eligible enemy sources (the common queue-only sparse case).
	byID := make(map[string]int, len(state.Tiles))
	coordinates := make(map[[2]int]int, len(planning))
	var aliases map[[2]int][]int
	legacy := false
	maxCoordinate := int(^uint(0)>>1) - 2
	for n, tile := range state.Tiles {
		if tile.X > maxCoordinate || tile.X < -maxCoordinate || tile.Y > maxCoordinate || tile.Y < -maxCoordinate {
			legacy = true
		}
		if state.Topology != nil {
			x, y, valid := state.Topology.Normalize(tile.X, tile.Y)
			if !valid || x != tile.X || y != tile.Y {
				legacy = true
			}
		}
		// The old ID lookup resolves FIRST; coordinate aliases remain distinct
		// authorized planning rows. Allocate extra buckets only for legacy ties.
		if _, exists := byID[tile.ID]; exists {
			continue
		}
		byID[tile.ID] = n
		if planning[tile.ID] != nil {
			point := [2]int{tile.X, tile.Y}
			if first, exists := coordinates[point]; exists {
				if aliases == nil {
					aliases = map[[2]int][]int{}
				}
				if len(aliases[point]) == 0 {
					aliases[point] = []int{first}
				}
				aliases[point] = append(aliases[point], n)
			} else {
				coordinates[point] = n
			}
		}
	}
	if legacy {
		// Preserve the original query predicate for unnormalized legacy geometry;
		// bounded neighbor enumeration is a proof valid only on normalized cells.
		for _, id := range sources {
			source, known := tileByID(state.Tiles, id)
			if !known {
				continue
			}
			for targetID, target := range planning {
				tile, _ := tileByID(state.Tiles, targetID)
				if state.Adjacent(source, tile) {
					target.EnemyZOC = true
				}
			}
		}
		return
	}
	for _, id := range sources {
		sourceIndex, known := byID[id]
		if !known {
			continue
		}
		source := state.Tiles[sourceIndex]
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				x, y := source.X+dx, source.Y+dy
				if state.Topology != nil {
					var ok bool
					x, y, ok = state.Topology.Normalize(x, y)
					if !ok {
						continue
					}
				}
				point := [2]int{x, y}
				target, known := coordinates[point]
				if !known {
					continue
				}
				targets := aliases[point]
				if len(targets) == 0 {
					targets = []int{target}
				}
				for _, n := range targets {
					tile := state.Tiles[n]
					// Tiny wraps may normalize a neighbor to self.
					if state.Adjacent(source, tile) {
						planning[tile.ID].EnemyZOC = true
					}
				}
			}
		}
	}
}
