package engine

import (
	"container/heap"
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// These costs are World::FDMove scratch values, not TradeAstar freight costs,
// geometric distances, observations or new permission to mutate a city cache.
type NativeGoodDistance struct {
	ID   string `json:"id"`
	Cost int32  `json:"cost"`
}

type nativeGoodDistanceCell struct{ x, y, cost, good int }
type NativeGoodDistanceFinder struct {
	grid        topology.Grid
	cells       []nativeGoodDistanceCell
	ids         map[string]int
	coordinates map[[2]int]int
	goods       []string
	present     int
}

// PrepareNativeGoodDistances owns only the actual canonical costs/goods/grid.
// It must never be given to an observer/chooser as hidden world intelligence.
func PrepareNativeGoodDistances(ctx context.Context, state State) (*NativeGoodDistanceFinder, error) {
	if ctx == nil {
		return nil, fmt.Errorf("good distances require context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if runtime == nil || runtime.NativeGoods == nil || runtime.NativeCellObjectsVersion != rules.NativeCellObjectsVersion || state.NativeGoodValues == nil || state.Topology == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	if err := validateNativeWorldGoodValues(state); err != nil {
		return nil, err
	}
	grid := *state.Topology
	if err := grid.Validate(); err != nil {
		return nil, err
	}
	if grid.Width > 1<<20 || grid.Height > 1<<20 || grid.Width > (1<<20)/grid.Height || len(state.Tiles) != grid.Width*grid.Height {
		return nil, fmt.Errorf("good distances require complete bounded grid")
	}
	objects, err := prepareNativeCellObjects(&state, runtime)
	if err != nil {
		return nil, err
	}
	f := &NativeGoodDistanceFinder{grid: grid, cells: make([]nativeGoodDistanceCell, len(state.Tiles)), ids: make(map[string]int, len(state.Tiles)), coordinates: make(map[[2]int]int, len(state.Tiles)), goods: make([]string, len(runtime.NativeGoods.Records))}
	slots := make(map[string]int, len(f.goods))
	present := make([]bool, len(f.goods))
	for n, row := range runtime.NativeGoods.Records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f.goods[n] = row.ID
		slots[row.ID] = n
	}
	for n, tile := range state.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		point := [2]int{tile.X, tile.Y}
		if !physicalBodyToken(tile.ID) || tile.X < 0 || tile.Y < 0 || tile.X >= grid.Width || tile.Y >= grid.Height {
			return nil, fmt.Errorf("invalid good-distance cell")
		}
		if _, ok := f.ids[tile.ID]; ok {
			return nil, fmt.Errorf("duplicate good-distance cell")
		}
		if _, ok := f.coordinates[point]; ok {
			return nil, fmt.Errorf("duplicate good-distance position")
		}
		if _, err := objects.cell(tile.ID); err != nil {
			return nil, err
		}
		good := -1
		if tile.GoodID != "" {
			var known bool
			good, known = slots[tile.GoodID]
			if !known {
				return nil, fmt.Errorf("good missing source record")
			}
			if !present[good] {
				present[good] = true
				f.present++
			}
		}
		f.ids[tile.ID] = n
		f.coordinates[point] = n
		f.cells[n] = nativeGoodDistanceCell{x: tile.X, y: tile.Y, cost: *tile.NativeEnvironment.TerrainMoveCost, good: good}
	}
	return f, nil
}

type nativeGoodDistanceNode struct {
	index int
	cost  int64
}
type nativeGoodDistanceHeap []nativeGoodDistanceNode

func (h nativeGoodDistanceHeap) Len() int { return len(h) }
func (h nativeGoodDistanceHeap) Less(i, j int) bool {
	if h[i].cost != h[j].cost {
		return h[i].cost < h[j].cost
	}
	return h[i].index < h[j].index
}
func (h nativeGoodDistanceHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *nativeGoodDistanceHeap) Push(v any)   { *h = append(*h, v.(nativeGoodDistanceNode)) }
func (h *nativeGoodDistanceHeap) Pop() any {
	old := *h
	n := len(old) - 1
	v := old[n]
	*h = old[:n]
	return v
}

func (f *NativeGoodDistanceFinder) Find(ctx context.Context, startID string) ([]NativeGoodDistance, error) {
	if ctx == nil {
		return nil, fmt.Errorf("good distances require context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f == nil {
		return nil, ErrNativeEconomyUnavailable
	}
	start, ok := f.ids[startID]
	if !ok {
		return nil, ErrNativeEconomyUnavailable
	}
	result := make([]NativeGoodDistance, len(f.goods))
	for n, id := range f.goods {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result[n].ID = id
	}
	// AI-095: the initial world's retained presence count is NOT the current
	// search target. Later additions/removals must not truncate or assert here.
	remaining := f.present
	if remaining == 0 {
		return result, nil
	}
	distances := make([]int64, len(f.cells))
	for n := range distances {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		distances[n] = math.MaxInt64
	}
	distances[start] = int64(f.cells[start].cost)
	queue := &nativeGoodDistanceHeap{{index: start, cost: distances[start]}}
	heap.Init(queue)
	for queue.Len() > 0 && remaining > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		node := heap.Pop(queue).(nativeGoodDistanceNode)
		if distances[node.index] != node.cost {
			continue
		}
		cell := f.cells[node.index]
		if cell.good >= 0 && result[cell.good].Cost == 0 {
			if node.cost > math.MaxInt32 {
				return nil, fmt.Errorf("source good distance overflow")
			}
			result[cell.good].Cost = int32(node.cost)
			remaining--
		}
		if remaining == 0 {
			break
		}
		for _, offset := range sourceRouteOffsets {
			x, y, valid := f.grid.Normalize(cell.x+offset[0], cell.y+offset[1])
			if !valid {
				continue
			}
			next := f.coordinates[[2]int{x, y}]
			cost := node.cost + int64(f.cells[next].cost)
			if cost < distances[next] {
				distances[next] = cost
				heap.Push(queue, nativeGoodDistanceNode{index: next, cost: cost})
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if remaining != 0 {
		return nil, fmt.Errorf("disconnected complete good-distance grid")
	}
	return result, nil
}
