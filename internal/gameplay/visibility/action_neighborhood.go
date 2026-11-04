package visibility

import "sort"

// Per immutable viewer projection, not persisted authority or a cross-viewer
// cache. Coordinates hold integer handles, not copies of the complete tile DTO.
type actionNeighborhood struct {
	legacy      bool // unsupported bounded proof: retain the exact full-scan predicate
	tiles       []TileProjection
	coordinates map[[2]int]int
	duplicates  map[[2]int][]int
	owners      map[string]map[string]bool
}

func prepareActionNeighborhood(p Projection) *actionNeighborhood {
	result := &actionNeighborhood{tiles: p.Tiles, coordinates: make(map[[2]int]int, len(p.Tiles)), owners: map[string]map[string]bool{}}
	ids := make(map[string]bool, len(p.Tiles))
	geometry := p.World.Geometry()
	maxCoordinate := int(^uint(0)>>1) - 2
	for n, tile := range p.Tiles {
		// Canonical projections satisfy these invariants. Query helpers also
		// support legacy aliases/out-of-grid data; never narrow their results.
		if ids[tile.ID] || tile.X > maxCoordinate || tile.X < -maxCoordinate || tile.Y > maxCoordinate || tile.Y < -maxCoordinate {
			result.legacy = true
		}
		ids[tile.ID] = true
		if geometry != nil {
			x, y, valid := geometry.Normalize(tile.X, tile.Y)
			if !valid || x != tile.X || y != tile.Y {
				result.legacy = true
			}
		}
		point := [2]int{tile.X, tile.Y}
		if first, exists := result.coordinates[point]; exists {
			if result.duplicates == nil {
				result.duplicates = map[[2]int][]int{}
			}
			if len(result.duplicates[point]) == 0 {
				result.duplicates[point] = []int{first}
			}
			result.duplicates[point] = append(result.duplicates[point], n)
		} else {
			result.coordinates[point] = n
		}
	}
	for _, unit := range p.Units {
		if unit.TileID != "" {
			if result.owners[unit.TileID] == nil {
				result.owners[unit.TileID] = map[string]bool{}
			}
			result.owners[unit.TileID][unit.OwnerID] = true
		}
	}
	return result
}
func (i *actionNeighborhood) foreignAt(tileID, actor string) bool {
	for owner := range i.owners[tileID] {
		if owner != actor {
			return true
		}
	}
	return false
}
func (i *actionNeighborhood) neighbors(p Projection, from TileProjection, includeCenter bool) []TileProjection {
	return i.candidates(p, from, includeCenter, false)
}

// Park uses distance <= 1, not adjacency-or-same-ID: coincident legacy cells
// with DIFFERENT IDs are included by the original predicate.
func (i *actionNeighborhood) parkCandidates(p Projection, from TileProjection) []TileProjection {
	return i.candidates(p, from, true, true)
}

func actionNeighborMatches(p Projection, from, tile TileProjection, includeCenter, park bool) bool {
	if park {
		return p.tileDistance(from, tile) <= 1
	}
	return p.adjacent(from, tile) || includeCenter && tile.ID == from.ID
}

func (i *actionNeighborhood) candidates(p Projection, from TileProjection, includeCenter, park bool) []TileProjection {
	if i.legacy {
		result := make([]TileProjection, 0)
		for _, tile := range i.tiles {
			if actionNeighborMatches(p, from, tile, includeCenter, park) {
				result = append(result, tile)
			}
		}
		return result
	}
	indices := make([]int, 0, 9)
	seen := map[int]bool{}
	geometry := p.World.Geometry()
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 && !includeCenter {
				continue
			}
			x, y := from.X+dx, from.Y+dy
			if geometry != nil {
				var valid bool
				x, y, valid = geometry.Normalize(x, y)
				if !valid {
					continue
				}
			}
			point := [2]int{x, y}
			first, known := i.coordinates[point]
			if !known {
				continue
			}
			candidates := i.duplicates[point]
			if len(candidates) == 0 {
				candidates = []int{first}
			}
			for _, n := range candidates {
				if seen[n] {
					continue
				}
				seen[n] = true
				tile := i.tiles[n]
				if actionNeighborMatches(p, from, tile, includeCenter, park) {
					indices = append(indices, n)
				}
			}
		}
	}
	// Preserve exact original projection traversal/action payload order, including
	// city attribution ties. Tiny-wrap duplicate coordinates are visited once.
	sort.Ints(indices)
	result := make([]TileProjection, 0, len(indices))
	for _, n := range indices {
		result = append(result, i.tiles[n])
	}
	return result
}
func preparedActionNeighborhood(p Projection, prepared []*actionNeighborhood) *actionNeighborhood {
	if len(prepared) == 1 && prepared[0] != nil {
		return prepared[0]
	}
	return prepareActionNeighborhood(p)
}
