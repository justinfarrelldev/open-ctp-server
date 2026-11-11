package engine

// Prove, rather than guess, a reusable direct prefix. Every route edge costs at
// least100 (10000 for all-air). A flat-grid diagonal at that bound is the UNIQUE
// shortest path. A human cardinal line is uniquely cheapest after the existing
// secondary axis preference. AI cardinal ties, wrapping, expensive/unknown cells
// and obstructed prefixes fall back to full A*, never to a guessed suffix.
// ALL remaining prefix cells and current cohort/detection/fuel/ZOC are rechecked
// on EVERY step; no old visibility, permission, budget or body outcome is cached.
func (p *preparedMovementRoute) minimumDirectPrefix() (Tile, bool) {
	s, order, runtime := p.state, p.order, p.runtime
	if p.spatial.legacy || p.group.pretty && runtime.Movement.RetailMovementVersion == 0 {
		return Tile{}, false
	}
	if s.Topology != nil && (s.Topology.WrapX() || s.Topology.WrapY()) {
		return Tile{}, false
	}
	sourceIndex, found := p.spatial.byID[order.TileID]
	if !found || !p.visible[order.TileID] {
		return Tile{}, false
	}
	from := s.Tiles[sourceIndex]
	// This is only a shortcut: extreme/offset legacy coordinates use ordinary A*.
	// Restrict before subtraction/addition to avoid introducing overflow here.
	bound := len(s.Tiles)
	for _, v := range []int{from.X, from.Y, order.TargetX, order.TargetY} {
		if v < -bound || v > bound {
			return Tile{}, false
		}
	}
	dx, dy := order.TargetX-from.X, order.TargetY-from.Y
	distance := max(absInt(dx), absInt(dy))
	if distance < 1 || distance > bound {
		return Tile{}, false
	}
	if absInt(dx) != absInt(dy) && distance != 1 && !(p.group.pretty && (dx == 0 || dy == 0)) {
		return Tile{}, false
	}
	sx, sy := 0, 0
	if dx < 0 {
		sx = -1
	} else if dx > 0 {
		sx = 1
	}
	if dy < 0 {
		sy = -1
	} else if dy > 0 {
		sy = 1
	}
	minimum := MovementRouteCost(Tile{}, Tile{}, 1, p.group.armyMax, p.group.allAir, p.group.pretty)
	var first Tile
	for step := 1; step <= distance; step++ {
		point := [2]int{from.X + sx*step, from.Y + sy*step}
		index, known := p.spatial.coordinates[point]
		if !known {
			return Tile{}, false
		}
		to := s.Tiles[index]
		if to.X != point[0] || to.Y != point[1] || !p.visible[to.ID] || !p.spatial.canEnter(p.known, runtime, order.PlayerID, p.group.movers, p.group.domains, to) {
			return Tile{}, false
		}
		cost, known := terrainCostAtTile(s, runtime, to)
		if !known || MovementRouteCost(Tile{}, Tile{}, cost, p.group.armyMax, p.group.allAir, p.group.pretty) != minimum || !p.group.possible(s, runtime, cost) {
			return Tile{}, false
		}
		if step < distance && !moversIgnoreZOC(p.group.movers) && p.spatial.inEnemyZOC(p.known, runtime, order.PlayerID, to, p.group.domains) {
			return Tile{}, false
		}
		if step == 1 {
			first = to
		}
	}
	return first, true
}

// A cached path is ONLY an existence proof for an exhausted stack's wait. It
// never selects a non-unique next step. Revalidate the ENTIRE remaining path:
// then full A* would find some admissible next step, every such step is
// unaffordable for the exhausted member, and ordinary execution would wait.
// Frontier-only/unknown/stale paths cannot suppress stop/completion notices.
func (p *preparedMovementRoute) canWaitOnPath(path []string) bool {
	if p.spatial.legacy || len(path) == 0 || len(path) > len(p.state.Tiles) || !p.visible[p.order.TileID] {
		return false
	}
	exhausted := false
	for _, member := range p.group.movers {
		first := member.FirstMove
		if p.runtime.Movement.RetailMovementVersion != 1 {
			first = nil
		}
		if !HasMovementAllowance(member.Movement, first) {
			exhausted = true
		}
	}
	if !exhausted {
		return false
	}
	index, known := p.spatial.byID[p.order.TileID]
	if !known {
		return false
	}
	from := p.state.Tiles[index]
	total := 0
	for n, id := range path {
		index, known := p.spatial.byID[id]
		if !known || !p.visible[id] {
			return false
		}
		to := p.state.Tiles[index]
		selected, known := p.spatial.coordinates[[2]int{to.X, to.Y}]
		if !known || selected != index || !p.state.adjacent(from, to) || !p.spatial.canEnter(p.known, p.runtime, p.order.PlayerID, p.group.movers, p.group.domains, to) {
			return false
		}
		cost, known := terrainCostAtTile(p.state, p.runtime, to)
		if !known || !p.group.possible(p.state, p.runtime, cost) {
			return false
		}
		primary := p.state.routeCostForVersion(p.runtime.Movement.RetailMovementVersion, from, to, cost, p.group.armyMax, p.group.allAir, p.group.pretty)
		if primary < 1 || total > int(^uint(0)>>1)-primary {
			return false
		}
		total += primary
		if n < len(path)-1 && !moversIgnoreZOC(p.group.movers) && p.spatial.inEnemyZOC(p.known, p.runtime, p.order.PlayerID, to, p.group.domains) {
			return false
		}
		from = to
	}
	return from.X == p.order.TargetX && from.Y == p.order.TargetY
}
