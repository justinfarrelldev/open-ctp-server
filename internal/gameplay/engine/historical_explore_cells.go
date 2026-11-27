package engine

// A historical route observation owns a fresh tile ID array and visibility
// map. Its grid and nested movement facts are not necessarily private.
func (r historicalBidRead) visibleCellMask() []bool {
	mask := make([]bool, len(r.observation.Tiles))
	for i := range r.observation.Tiles {
		mask[i] = r.visible[r.observation.Tiles[i].ID]
	}
	return mask
}

// Only one invocation of historical Sort owns these tile IDs and the seen
// map. Do not attach this mask to a reusable spatial index, a live route,
// or a cached bid. Background routes already have an adjacency index.
func (p *nativeHumanSortRoutePreparation) exploreCells() []bool {
	if p == nil || p.borrowedObservation == nil {
		return nil
	}
	if p.visibleCells == nil {
		p.visibleCells = p.borrowedObservation.visibleCellMask()
	}
	return p.visibleCells
}
