package engine

// MovementRouteCost retains UnitAstar's terrain cap/air routing costs, NOT its
// skew-coordinate DecayOrtho discount. Client screen coordinates are proportional
// to (x-y,x+y); discounting selected map directions makes equally costly human
// zigzags cheaper than a direct route. Primary route cost is orientation-neutral.
// The old arguments stay source-compatible; styling is a separate secondary tie,
// never movement expenditure or permission. Hundredths preserve integer scaling.
func MovementRouteCost(from, to Tile, terrainCost, armyMax int, allAir, pretty bool) int {
	cost := min(terrainCost, armyMax)
	if allAir {
		cost = 100
	}
	return max(1, cost) * 100
}

// MovementRoutePreference minimizes unnecessary coordinate backtracking ONLY
// among equal primary-cost routes for humans. An adjacent cardinal step uses one
// coordinate axis, a diagonal two. Thus opposing diagonal excursions cannot beat
// a direct equal-terrain route; all signs/axes and wrapped deltas are symmetric.
// AI gets zero, retaining its existing cost/ID ties. Inputs must be adjacent
// normalized displacements, as supplied by both authoritative and viewer routing.
func MovementRoutePreference(from, to Tile, pretty bool) int {
	if !pretty {
		return 0
	}
	axes := 0
	if from.X != to.X {
		axes++
	}
	if from.Y != to.Y {
		axes++
	}
	return axes
}

// MovementRouteEstimate adapts normalized distance to the server's bounded,
// eight-neighbor coordinate grid. minimum is a viewer-known lower bound, not a
// query of hidden terrain (the released nearby-cost heuristic reads the world).
func MovementRouteEstimate(from, to Tile, minimum int) int {
	return max(absInt(from.X-to.X), absInt(from.Y-to.Y)) * minimum
}
