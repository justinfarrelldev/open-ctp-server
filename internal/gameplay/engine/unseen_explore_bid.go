package engine

import "context"

// For an unseen target the ordinary route search exhausts the visible graph.
// The target changes only the order of the heap and the ranking of its frontier
// nodes, not membership in that frontier. A successful search proves at least
// one reachable boundary/ZOC node exists. It proves another unseen target can
// receive a bid only if *every* possible first leg passes the final own-unit
// allowance check. Otherwise its particular path/preference can matter.
func (p *preparedMovementRoute) unseenBidTarget() bool {
	g := p.spatial.geometry
	grid := p.state.Topology
	x, y := p.order.TargetX, p.order.TargetY
	if grid == nil || g.negativeCoordinates || g.maxX >= grid.Width || g.maxY >= grid.Height || x < 0 || y < 0 || x >= grid.Width || y >= grid.Height {
		return false
	}
	if _, emptyID := g.byID[""]; emptyID {
		return false
	}
	n, exists := g.coordinates[[2]int{x, y}]
	return exists && !p.visible[g.tiles[n].ID]
}

func (p *preparedMovementRoute) allExploreExitsAdmitted(unit Unit) bool {
	origin, ok := p.explorationTile(context.Background(), unit.TileID)
	if !ok || !p.visible[origin.ID] {
		return false
	}
	var scratch [8]int
	neighbors, ok := p.visibleAdjacentHandles(context.Background(), origin, &scratch)
	if !ok || len(neighbors) == 0 {
		return false
	}
	for _, n := range neighbors {
		valid, err := p.exploreStepAllowed(context.Background(), unit, p.state.Tiles[n])
		if err != nil || !valid {
			return false
		}
	}
	return true
}
