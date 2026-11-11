package engine

// TileDelta returns the shortest signed displacement on the pinned map. Legacy
// saves without geometry remain bounded; they are never silently reinterpreted.
func (s State) TileDelta(from, to Tile) (int, int) {
	if s.Topology != nil {
		return s.Topology.Delta(from.X, from.Y, to.X, to.Y)
	}
	return to.X - from.X, to.Y - from.Y
}

// TileDistance preserves the engine's Manhattan range metric, using wrapped
// displacements. Eight-neighbor adjacency and A* use Chebyshev distance instead.
func (s State) TileDistance(from, to Tile) int {
	dx, dy := s.TileDelta(from, to)
	return absInt(dx) + absInt(dy)
}

// Adjacent reports eight-neighbor adjacency, including supported seams.
func (s State) Adjacent(from, to Tile) bool { return s.adjacent(from, to) }
func (s State) adjacent(from, to Tile) bool {
	dx, dy := s.TileDelta(from, to)
	return (dx != 0 || dy != 0) && absInt(dx) <= 1 && absInt(dy) <= 1
}
func (s State) coordinate(x, y int) ([2]int, bool) {
	if s.Topology != nil {
		nx, ny, ok := s.Topology.Normalize(x, y)
		return [2]int{nx, ny}, ok
	}
	return [2]int{x, y}, true
}
func (s State) routeEstimate(from, to Tile, minimum int) int {
	dx, dy := s.TileDelta(from, to)
	return max(absInt(dx), absInt(dy)) * minimum
}
func (s State) routeCost(from, to Tile, cost, armyMax int, allAir, pretty bool) int {
	return s.routeCostForVersion(1, from, to, cost, armyMax, allAir, pretty)
}
func (s State) routeCostForVersion(version int, from, to Tile, cost, armyMax int, allAir, pretty bool) int {
	dx, dy := s.TileDelta(from, to)
	return MovementRouteCostForVersion(version, Tile{}, Tile{X: dx, Y: dy}, cost, armyMax, allAir, pretty)
}
