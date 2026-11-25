package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// A prepared scalar territory change, not permission or source callback
// completion. The top-level tile slice is owned; untouched nested tile facts
// remain the same already-owned trial data and are never mutated here.
type nativeCityInfluenceTransition struct {
	Tiles        []Tile
	Geometry     *topology.Grid
	TailRequired bool
	SizeDelta    int
}

// CityData::AdjustSizeIndices -> GenerateCityInfluence/ExpandInfluence. Native
// economy explicitly declares RECT geometry, not raw skew MapPoint equivalence.
// This changes ONLY this city's influence. Never globally clear/re-sort cities.
// Callers own publication/staleness checks and actual vision/TAIL callbacks.
func prepareNativeCityInfluenceTransition(ctx context.Context, state State, city City, oldPopulation, newPopulation int, runtime *rules.RuntimeRules) (nativeCityInfluenceTransition, error) {
	var out nativeCityInfluenceTransition
	if ctx == nil || runtime == nil || runtime.NativeEconomy == nil || runtime.NativeEconomy.Geometry != rules.NativeEconomyGeometry || len(runtime.NativeEconomy.Sizes) == 0 || oldPopulation < 0 || newPopulation < 0 || oldPopulation > math.MaxInt32 || newPopulation > math.MaxInt32 || len(state.Tiles) == 0 || len(state.Tiles) > retail.MaxAnalysisGridCells {
		return out, ErrNativeEconomyUnavailable
	}
	// Own all inputs before the first borrowed cancellation callback. Only
	// scalar tile ownership/coordinates and these two immutable size records
	// participate; no later callback may change the prepared flood's graph.
	tiles := append([]Tile(nil), state.Tiles...)
	cityID, ownerID, centerID := city.ID, city.OwnerID, city.TileID
	oldIndex, newIndex := nativeSizeIndex(runtime.NativeEconomy, oldPopulation), nativeSizeIndex(runtime.NativeEconomy, newPopulation)
	oldSize, newSize := runtime.NativeEconomy.Sizes[oldIndex], runtime.NativeEconomy.Sizes[newIndex]
	var geometry *topology.Grid
	if state.Topology != nil {
		g := *state.Topology
		if err := g.Validate(); err != nil {
			return out, err
		}
		if g.Width > retail.MaxAnalysisGridCells || g.Height > retail.MaxAnalysisGridCells/g.Width {
			return out, ErrNativeEconomyUnavailable
		}
		geometry = &g
	}
	if runtime.NativeCellObjectsVersion != "" && (runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion || geometry == nil || len(tiles) != geometry.Width*geometry.Height) {
		// Selected native physical facts cannot treat missing cells as terrain
		// barriers or borrow a sparse legacy graph and claim completed growth.
		return out, ErrNativeEconomyUnavailable
	}
	if oldSize.IntRadius < 0 || oldSize.IntRadius > 64 || newSize.IntRadius < 0 || newSize.IntRadius > 64 || newSize.SquaredRadius < 0 || newSize.SquaredRadius > 2*newSize.IntRadius*newSize.IntRadius {
		return out, ErrNativeEconomyUnavailable
	}
	grid := make(map[[2]int]int, len(tiles))
	ids := make(map[string]bool, len(tiles))
	center := -1
	for n, tile := range tiles {
		if tile.ID == "" || ids[tile.ID] || tile.X < math.MinInt32 || tile.X > math.MaxInt32 || tile.Y < math.MinInt32 || tile.Y > math.MaxInt32 {
			return out, ErrNativeEconomyUnavailable
		}
		point := [2]int{tile.X, tile.Y}
		if _, duplicate := grid[point]; duplicate {
			return out, ErrNativeEconomyUnavailable
		}
		if geometry != nil && (tile.X < 0 || tile.X >= geometry.Width || tile.Y < 0 || tile.Y >= geometry.Height) {
			return out, ErrNativeEconomyUnavailable
		}
		grid[point] = n
		ids[tile.ID] = true
		if tile.ID == centerID {
			center = n
		}
	}
	if center < 0 || cityID == "" || ownerID == "" || tiles[center].InfluenceCityID != cityID || tiles[center].OwnerID != ownerID {
		return out, ErrNativeEconomyUnavailable
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out = nativeCityInfluenceTransition{Tiles: tiles, Geometry: geometry, TailRequired: newIndex == 0 || newIndex != oldIndex, SizeDelta: oldIndex - newIndex}
	if !out.TailRequired {
		return out, nil
	}
	origin := tiles[center]
	delta := func(tile Tile) (int64, int64) {
		if geometry != nil {
			x, y := geometry.Delta(origin.X, origin.Y, tile.X, tile.Y)
			return int64(x), int64(y)
		}
		return int64(tile.X) - int64(origin.X), int64(tile.Y) - int64(origin.Y)
	}
	if newIndex < oldIndex {
		// CityInfluenceIterator visits this city's assignments in the OLD square,
		// not every city's claims and not a nearest-city partition. National owner
		// survives a cleared assignment. The center is never cleared.
		for n := range tiles {
			if err := ctx.Err(); err != nil {
				return nativeCityInfluenceTransition{}, err
			}
			if n == center || tiles[n].InfluenceCityID != cityID {
				continue
			}
			dx, dy := delta(tiles[n])
			r := int64(oldSize.IntRadius)
			if dx >= -r && dx <= r && dy >= -r && dy <= r {
				tiles[n].InfluenceCityID = ""
			}
		}
	}
	// Source marks the center visited, then expands four neighbors. Use an
	// iterative bounded graph to avoid recursive stack growth/tiny-wrap repeats.
	seen := map[int]bool{center: true}
	queue := []int{center}
	for head := 0; head < len(queue); head++ {
		if err := ctx.Err(); err != nil {
			return nativeCityInfluenceTransition{}, err
		}
		cell := tiles[queue[head]]
		for _, step := range [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			x, y := int64(cell.X)+int64(step[0]), int64(cell.Y)+int64(step[1])
			if x < math.MinInt32 || x > math.MaxInt32 || y < math.MinInt32 || y > math.MaxInt32 {
				continue
			}
			point := [2]int{int(x), int(y)}
			if geometry != nil {
				nx, ny, valid := geometry.Normalize(point[0], point[1])
				if !valid {
					continue
				}
				point = [2]int{nx, ny}
			}
			n, exists := grid[point]
			if !exists || seen[n] {
				continue
			}
			seen[n] = true
			tile := &tiles[n]
			if tile.InfluenceCityID != "" && tile.InfluenceCityID != cityID {
				continue
			}
			dx, dy := delta(*tile)
			r := int64(newSize.IntRadius)
			if dx < -r || dx > r || dy < -r || dy > r || dx*dx+dy*dy > int64(newSize.SquaredRadius) {
				continue
			}
			tile.InfluenceCityID = cityID
			// ExpandInfluence replaces national ownership when no OTHER city claims
			// the cell, even if a foreign national border previously covered it.
			tile.OwnerID = ownerID
			queue = append(queue, n)
		}
	}
	return out, nil
}
