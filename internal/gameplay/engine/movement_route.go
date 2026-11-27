package engine

import (
	"container/heap"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// MovementSight is the same geometric sight used by the viewer projection.
// Routing reads terrain/occupants only inside this set, never fogged live cells.
func MovementSight(state State, playerID string, globalRadar bool) map[string]bool {
	return movementSightCache.query(state, playerID, globalRadar)
}

type routeNode struct {
	id         string
	cost       int // g: entry costs already paid, scaled by 100
	preference int // secondary human-only path shape; never movement cost
	estimate   int // f = g + admissible remaining cost
}
type routeQueue []routeNode

func (q routeQueue) Len() int { return len(q) }
func (q routeQueue) Less(i, j int) bool {
	if q[i].estimate != q[j].estimate {
		return q[i].estimate < q[j].estimate
	}
	if q[i].preference != q[j].preference {
		return q[i].preference < q[j].preference
	}
	if q[i].cost == q[j].cost {
		return q[i].id < q[j].id
	}
	return q[i].cost < q[j].cost
}
func (q routeQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *routeQueue) Push(x any)   { *q = append(*q, x.(routeNode)) }
func (q *routeQueue) Pop() any     { old := *q; n := old[len(old)-1]; *q = old[:len(old)-1]; return n }

// nextMovementStep uses released UnitAstar-style A* over a visible route, or explores a reachable
// visible frontier toward an unseen destination. Stable ID ties make replay
// independent of map/slice iteration. Every step re-admits current observations;
// only a proven unique minimum-cost prefix avoids full A*. No hidden path is persisted.
func nextMovementStep(state State, order MovementOrder, runtime *rules.RuntimeRules) (Tile, bool) {
	prepared, known := prepareMovementRoute(state, order, runtime, nil)
	if !known {
		return Tile{}, false
	}
	if first, proven := prepared.minimumDirectPrefix(); proven {
		return first, true
	}
	return prepared.search()
}

// Use the current sight set, not a previous route's reachability. With unique
// geometry the index resolves each visible ID to exactly the tile the ordered
// scan would select. Aliased IDs or coordinates need the original last-match
// ordering for both the tile map and destination.
func (p *preparedMovementRoute) visibleRouteNodes() (map[string]Tile, string) {
	state, order, visible := p.state, p.order, p.visible
	tiles := map[string]Tile{}
	targetID := ""
	if !p.spatial.legacy && len(visible) < len(state.Tiles) {
		for id, seen := range visible {
			if !seen {
				continue
			}
			n, ok := p.spatial.byID[id]
			if !ok {
				continue
			}
			tile := state.Tiles[n]
			tiles[id] = tile
			if tile.X == order.TargetX && tile.Y == order.TargetY {
				targetID = id
			}
		}
		return tiles, targetID
	}
	for _, tile := range state.Tiles {
		if visible[tile.ID] {
			tiles[tile.ID] = tile
			if tile.X == order.TargetX && tile.Y == order.TargetY {
				targetID = tile.ID
			}
		}
	}
	return tiles, targetID
}

// Full unchanged A* fallback remains separate from the proven unique-prefix
// shortcut, allowing direct differential verification of every shortcut choice.
func (p *preparedMovementRoute) search() (Tile, bool) {
	inputs, targetID := p.prepareSearchInputs()
	return p.searchWithInputs(inputs, targetID)
}

// These inputs are independent of the target but not of the mover, terrain
// or viewer. They never carry an A* result or stand in for a movement check.
type routeSearchInputs struct {
	tiles   map[string]Tile
	costs   map[string]int
	minimum int
}

func (p *preparedMovementRoute) prepareSearchInputs() (routeSearchInputs, string) {
	state, runtime, spatial := p.state, p.runtime, p.spatial
	armyMax, allAir, pretty := p.group.armyMax, p.group.allAir, p.group.pretty
	tiles, targetID := p.visibleRouteNodes()
	// Unlike the original nearby-world heuristic, this lower bound reads only
	// visible costs and cannot overestimate after capped/pretty entry costs.
	minimum := int(^uint(0) >> 1)
	costs := make(map[string]int, len(tiles))
	for _, tile := range tiles {
		// ID wrappers historically resolve FIRST, even for ambiguous legacy
		// arrays; the visible route-node map intentionally retains LAST.
		first := state.Tiles[spatial.byID[tile.ID]]
		if cost, ok := terrainCostAtTile(state, runtime, first); ok {
			costs[tile.ID] = cost
			minimum = min(minimum, MovementRouteCostForVersion(runtime.Movement.RetailMovementVersion, Tile{}, Tile{}, cost, armyMax, allAir, pretty))
		}
	}
	if allAir && minimum != int(^uint(0)>>1) {
		minimum = min(minimum, 9000)
	} // UnitAstar::EstimateFutureCost: 90 points.
	return routeSearchInputs{tiles, costs, minimum}, targetID
}

func (p *preparedMovementRoute) searchWithInputs(inputs routeSearchInputs, targetID string) (Tile, bool) {
	p.path = nil
	tiles, costs, minimum := inputs.tiles, inputs.costs, inputs.minimum
	if minimum == int(^uint(0)>>1) {
		return Tile{}, false
	}
	state, order, runtime := p.state, p.order, p.runtime
	visible, known, spatial := p.visible, p.known, p.spatial
	movers, domains := p.group.movers, p.group.domains
	armyMax, allAir, pretty := p.group.armyMax, p.group.allAir, p.group.pretty
	target := Tile{X: order.TargetX, Y: order.TargetY}
	best := map[string]int{order.TileID: 0}
	bestPreference := map[string]int{order.TileID: 0}
	previous := map[string]string{}
	queue := &routeQueue{{id: order.TileID, estimate: state.routeEstimate(tiles[order.TileID], target, minimum)}}
	heap.Init(queue)
	frontier := ""
	frontierDistance := int(^uint(0) >> 1)
	for queue.Len() > 0 {
		current := heap.Pop(queue).(routeNode)
		if best[current.id] != current.cost || bestPreference[current.id] != current.preference {
			continue
		}
		from := tiles[current.id]
		if current.id == targetID {
			first, found := firstRouteTile(tiles, previous, order.TileID, current.id)
			if found {
				p.path = movementRoutePath(previous, order.TileID, current.id)
			}
			return first, found
		}
		neighbors := []string{}
		boundary := false
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				point, valid := state.coordinate(from.X+dx, from.Y+dy)
				index, exists := spatial.coordinates[point]
				if !valid || !exists {
					continue
				}
				id := spatial.tiles[index].ID
				if id == current.id {
					continue
				}
				if !visible[id] {
					boundary = true
					continue
				}
				neighbors = append(neighbors, id)
			}
		}
		zoc := current.id != order.TileID && !moversIgnoreZOC(movers) && spatial.inEnemyZOC(known, runtime, order.PlayerID, from, domains)
		if targetID == "" && (boundary || zoc) && current.id != order.TileID {
			distance := state.routeEstimate(from, target, 1)
			if distance < frontierDistance || (distance == frontierDistance && (frontier == "" || current.cost < best[frontier] || (current.cost == best[frontier] && (current.preference < bestPreference[frontier] || current.preference == bestPreference[frontier] && current.id < frontier)))) {
				frontier, frontierDistance = current.id, distance
			}
		}
		if zoc {
			continue
		}
		sort.Strings(neighbors)
		for _, id := range neighbors {
			to := tiles[id]
			if p.avoidForeignTerritory && to.OwnerID != "" && to.OwnerID != order.PlayerID {
				continue
			}
			if !spatial.canEnter(known, runtime, order.PlayerID, movers, domains, to) {
				continue
			}
			cost, ok := costs[id]
			if !ok {
				continue
			}
			possible := p.group.possible(state, runtime, cost)
			cost = state.routeCostForVersion(runtime.Movement.RetailMovementVersion, from, to, cost, armyMax, allAir, pretty)
			if !possible || current.cost > int(^uint(0)>>1)-cost {
				continue
			}
			total := current.cost + cost
			dx, dy := state.TileDelta(from, to)
			preference := current.preference + MovementRoutePreferenceForVersion(runtime.Movement.RetailMovementVersion, Tile{}, Tile{X: dx, Y: dy}, pretty)
			if old, seen := best[id]; seen && (old < total || old == total && bestPreference[id] <= preference) {
				continue
			}
			best[id], previous[id], bestPreference[id] = total, current.id, preference
			heap.Push(queue, routeNode{id: id, cost: total, preference: preference, estimate: total + state.routeEstimate(to, target, minimum)})
		}
	}
	if frontier != "" {
		return firstRouteTile(tiles, previous, order.TileID, frontier)
	}
	return Tile{}, false
}

func firstRouteTile(tiles map[string]Tile, previous map[string]string, origin, target string) (Tile, bool) {
	if target == origin {
		return Tile{}, false
	}
	for previous[target] != "" && previous[target] != origin {
		target = previous[target]
	}
	tile, ok := tiles[target]
	return tile, ok && previous[target] == origin
}

func movementRoutePath(previous map[string]string, origin, target string) []string {
	path := []string{}
	for count := 0; count <= len(previous); count++ {
		if target == origin {
			for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
				path[i], path[j] = path[j], path[i]
			}
			return path
		}
		path = append(path, target)
		target = previous[target]
		if target == "" {
			return nil
		}
	}
	return nil
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
