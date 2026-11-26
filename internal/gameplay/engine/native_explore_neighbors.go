package engine

import (
	"context"
	"slices"
)

// The prepared geometry is immutable during a background search. Preserve the
// scan for borrowed cancellation checkpoints and ambiguous legacy geometry.
func (r *preparedMovementRoute) exploreGeometry(ctx context.Context) *movementRouteGeometry {
	if ctx != context.Background() || r.spatial == nil {
		return nil
	}
	g := r.spatial.geometry
	tiles := r.state.Tiles
	if g == nil || g.ambiguous || len(tiles) == 0 || len(g.tiles) != len(tiles) || &tiles[0] != &g.tiles[0] {
		return nil
	}
	return g
}

func (r *preparedMovementRoute) visibleAdjacentHandles(ctx context.Context, origin Tile, scratch *[8]int) ([]int, bool) {
	g := r.exploreGeometry(ctx)
	grid := r.state.Topology
	if g == nil || grid == nil || g.negativeCoordinates || g.maxX >= grid.Width || g.maxY >= grid.Height {
		return nil, false
	}
	handles := scratch[:0]
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			point, valid := r.state.coordinate(origin.X+dx, origin.Y+dy)
			if !valid {
				continue
			}
			n, ok := g.coordinates[point]
			if !ok {
				continue
			}
			tile := &g.tiles[n]
			if r.visible[tile.ID] && r.state.adjacent(origin, *tile) && !slices.Contains(handles, n) {
				handles = append(handles, n)
			}
		}
	}
	slices.Sort(handles)
	return handles, true
}

func (r *preparedMovementRoute) explorationTile(ctx context.Context, id string) (Tile, bool) {
	if g := r.exploreGeometry(ctx); g != nil {
		if n, ok := g.byID[id]; ok {
			return g.tiles[n], true
		}
		return Tile{}, false
	}
	return tileByID(r.state, id)
}

// A borrowed checkpoint may edit even the same backing slice. The immutable
// lookup keys, not g.tiles (a live alias), witness each original ID and point
// at its exact position. Bounds and uniqueness depend only on these keys.
type checkedExploreGeometry struct {
	index *movementRouteGeometry
	keys  []exploreTileKey // allocated only when the same layout is used twice
}
type exploreTileKey struct {
	id   string
	x, y int
}

func (c *checkedExploreGeometry) matchExploreTiles(tiles []Tile) *movementRouteGeometry {
	g := c.index
	if g == nil || g.ambiguous || len(tiles) == 0 || len(g.tiles) != len(tiles) || &tiles[0] != &g.tiles[0] {
		return nil
	}
	if c.keys != nil {
		for i, k := range c.keys {
			t := &tiles[i]
			if t.X != k.x || t.Y != k.y || t.ID != k.id {
				return nil
			}
		}
		return g
	}
	// On the second call the source may already differ from the initial
	// index. Check captured map keys before admitting the sequential witness.
	for i := range tiles {
		t := &tiles[i]
		if n, ok := g.byID[t.ID]; !ok || n != i {
			return nil
		}
		if n, ok := g.coordinates[[2]int{t.X, t.Y}]; !ok || n != i {
			return nil
		}
	}
	c.keys = make([]exploreTileKey, len(tiles))
	for i := range tiles {
		t := &tiles[i]
		c.keys[i] = exploreTileKey{t.ID, t.X, t.Y}
	}
	return g
}
