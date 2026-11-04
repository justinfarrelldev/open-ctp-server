package engine

// Frozen old A* copied verbatim except its function name from parent 9dfdb40d15e8d1e82228cefa349b354e7bf6cd94.
// Function SHA256 before rename: 5288ea65622ccad1183e587c89e5afa4638311955a8f77925e16949c8680dde0. Never update from the optimized search.
import (
	"container/heap"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"sort"
)

func frozenOriginalNextMovementStep(state State, order MovementOrder, runtime *rules.RuntimeRules) (Tile, bool) {
	visible := MovementSight(state, order.PlayerID, true)
	// Keep execution's full state separate: routing sees only detected units.
	known := state
	known.Units = nil
	for _, unit := range state.Units {
		if MovementUnitVisible(state, order.PlayerID, visible, unit) {
			known.Units = append(known.Units, unit)
		}
	}
	tiles := map[string]Tile{}
	coordinates := map[[2]int]string{}
	targetID := ""
	for _, tile := range state.Tiles {
		coordinates[[2]int{tile.X, tile.Y}] = tile.ID
		if visible[tile.ID] {
			tiles[tile.ID] = tile
			if tile.X == order.TargetX && tile.Y == order.TargetY {
				targetID = tile.ID
			}
		}
	}
	leader, ok := unitByID(state, order.UnitID)
	if !ok {
		return Tile{}, false
	}
	movers := make([]*Unit, 0, len(order.UnitIDs))
	for _, id := range order.UnitIDs {
		member, ok := unitByID(state, id)
		if !ok {
			return Tile{}, false
		}
		movers = append(movers, member)
	}
	domains := movementDomains(state, *leader)
	armyMax := int(^uint(0) >> 1)
	allAir := true
	for _, member := range movers {
		allowance := member.MaxMovement
		if definition, ok := runtime.Unit(member.TypeID); ok {
			allowance = definition.Movement
		}
		if allowance < 1 {
			allowance = runtime.Starter.Movement
		}
		armyMax = min(armyMax, max(1, allowance))
		allAir = allAir && member.Domain == DomainAir
	}
	player, _ := playerByIDValue(state, order.PlayerID)
	pretty := player.Controller != ControllerAI
	// Unlike the original nearby-world heuristic, this lower bound reads only
	// visible costs and cannot overestimate after capped/pretty entry costs.
	minimum := int(^uint(0) >> 1)
	for id := range tiles {
		if cost, ok := terrainCost(state, runtime, id); ok {
			minimum = min(minimum, MovementRouteCost(Tile{}, Tile{}, cost, armyMax, allAir, pretty))
		}
	}
	if minimum == int(^uint(0)>>1) {
		return Tile{}, false
	}
	if allAir {
		minimum = min(minimum, 9000)
	} // UnitAstar::EstimateFutureCost: 90 points.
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
			return firstRouteTile(tiles, previous, order.TileID, current.id)
		}
		neighbors := []string{}
		boundary := false
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if dx == 0 && dy == 0 {
					continue
				}
				point, valid := state.coordinate(from.X+dx, from.Y+dy)
				id, exists := coordinates[point]
				if !valid || !exists || id == current.id {
					continue
				}
				if !visible[id] {
					boundary = true
					continue
				}
				neighbors = append(neighbors, id)
			}
		}
		zoc := current.id != order.TileID && !moversIgnoreZOC(movers) && inEnemyZOC(known, runtime, order.PlayerID, current.id, domains)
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
			if !canEnterMovementTile(known, runtime, order.PlayerID, movers, domains, to) {
				continue
			}
			cost, ok := terrainCost(state, runtime, id)
			if !ok {
				continue
			}
			possible := true
			for _, member := range movers {
				cost := UnitStepCost(runtime.Movement.RetailMovementVersion, member.Domain, cost)
				if member.MaxFuel > 0 && (member.MaxFuel < cost || (member.Fuel < cost && !unitCanRefuel(state, *member))) {
					possible = false
				}
				if runtime.Movement.RetailMovementVersion != 1 && refreshedUnitMovement(state, *member, runtime.Starter.Movement) < cost {
					possible = false
				}
			}
			cost = state.routeCost(from, to, cost, armyMax, allAir, pretty)
			if !possible || current.cost > int(^uint(0)>>1)-cost {
				continue
			}
			total := current.cost + cost
			dx, dy := state.TileDelta(from, to)
			preference := current.preference + MovementRoutePreference(Tile{}, Tile{X: dx, Y: dy}, pretty)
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
