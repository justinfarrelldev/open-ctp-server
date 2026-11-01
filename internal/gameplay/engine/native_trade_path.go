package engine

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

var ErrNativeTradeNoPath = errors.New("native explored trade path unavailable")

// WORLD_DIRECTION identities in directions.h, explicitly projected to RECT.
// Their occurrence is retained even when tiny wraps give the same destination.
type SourceRouteDirection uint8

const (
	SourceRouteNorth SourceRouteDirection = iota
	SourceRouteNortheast
	SourceRouteEast
	SourceRouteNorthwest
	SourceRouteSoutheast
	SourceRouteWest
	SourceRouteSouthwest
	SourceRouteSouth
)

var sourceRouteOffsets = [...][2]int{{0, -1}, {1, -1}, {1, 0}, {-1, -1}, {1, 1}, {-1, 0}, {-1, 1}, {0, 1}}

func SourceRouteDirectionCost(direction SourceRouteDirection) (float32, error) {
	switch direction {
	case SourceRouteNortheast, SourceRouteNorthwest, SourceRouteSoutheast, SourceRouteSouthwest:
		return float32(5) * float32(.95), nil
	case SourceRouteNorth, SourceRouteEast, SourceRouteWest, SourceRouteSouth:
		return 5, nil
	default:
		return 0, fmt.Errorf("unknown source trade direction")
	}
}

type NativeTradePathQuote struct {
	Path          []string
	Directions    []SourceRouteDirection
	Cost          float32
	TransportCost int
}
type nativeTradePathCell struct {
	id       string
	x, y     int
	explored bool
}

// The prepared graph owns ONLY geometry and the payer's sticky explored set.
// Live terrain, units, foreign observations, resources and RNG are never retained.
type NativeTradePathfinder struct {
	cells       []nativeTradePathCell
	ids         map[string]int
	coordinates map[[2]int]int
	grid        *topology.Grid
	coefficient float64
}

func PrepareNativeTradePathfinder(ctx context.Context, state State, payer string) (*NativeTradePathfinder, error) {
	if ctx == nil {
		return nil, fmt.Errorf("trade path requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	if runtime == nil || runtime.NativeTradeRoutes == nil || runtime.NativeTradeRoutes.Version != rules.NativeTradeRoutesVersion || runtime.NativeTradeRoutes.Geometry != rules.NativeTradeRoutesGeometry {
		return nil, ErrNativeTradeNoPath
	}
	if _, known := playerByIDValue(state, payer); !known {
		return nil, ErrNativeTradeNoPath
	}
	if len(state.Tiles) == 0 || len(state.Tiles) > 1<<20 {
		return nil, fmt.Errorf("trade geometry exceeds bound")
	}
	finder := &NativeTradePathfinder{cells: make([]nativeTradePathCell, 0, len(state.Tiles)), ids: make(map[string]int, len(state.Tiles)), coordinates: make(map[[2]int]int, len(state.Tiles)), coefficient: runtime.NativeTradeRoutes.CaravanCoefficient}
	if state.Topology != nil {
		grid := *state.Topology
		if err := grid.Validate(); err != nil {
			return nil, err
		}
		finder.grid = &grid
	}
	for _, tile := range state.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !physicalBodyToken(tile.ID) {
			return nil, fmt.Errorf("invalid trade tile reference")
		}
		if _, duplicate := finder.ids[tile.ID]; duplicate {
			return nil, fmt.Errorf("duplicate trade tile reference")
		}
		point := [2]int{tile.X, tile.Y}
		if _, duplicate := finder.coordinates[point]; duplicate {
			return nil, fmt.Errorf("duplicate trade coordinates")
		}
		if finder.grid != nil && (tile.X < 0 || tile.Y < 0 || tile.X >= finder.grid.Width || tile.Y >= finder.grid.Height) {
			return nil, fmt.Errorf("noncanonical trade coordinates")
		}
		if tile.X == math.MinInt || tile.X == math.MaxInt || tile.Y == math.MinInt || tile.Y == math.MaxInt {
			return nil, fmt.Errorf("trade neighbor coordinate overflow")
		}
		index := len(finder.cells)
		finder.ids[tile.ID] = index
		finder.coordinates[point] = index
		finder.cells = append(finder.cells, nativeTradePathCell{id: tile.ID, x: tile.X, y: tile.Y})
	}
	for _, observation := range state.Fog {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if observation.PlayerID != payer {
			continue
		}
		if observation.Turn < 0 || observation.Turn > state.Phase.Turn {
			return nil, fmt.Errorf("future/invalid payer exploration")
		}
		if index, known := finder.ids[observation.TileID]; known {
			finder.cells[index].explored = true
		}
	}
	return finder, nil
}

func FindNativeTradePath(ctx context.Context, state State, payer string, waypoints []string) (NativeTradePathQuote, error) {
	finder, err := PrepareNativeTradePathfinder(ctx, state, payer)
	if err != nil {
		return NativeTradePathQuote{}, err
	}
	return finder.Find(ctx, waypoints)
}

func (f *NativeTradePathfinder) Find(ctx context.Context, waypoints []string) (NativeTradePathQuote, error) {
	var zero NativeTradePathQuote
	if ctx == nil {
		return zero, fmt.Errorf("trade path requires context")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if f == nil || len(waypoints) < 2 || len(waypoints) > 4096 {
		return zero, fmt.Errorf("invalid trade waypoint count")
	}
	indices := make([]int, len(waypoints))
	for n, id := range waypoints {
		index, known := f.ids[id]
		if !known || !f.cells[index].explored {
			return zero, ErrNativeTradeNoPath
		}
		indices[n] = index
	}
	quote := NativeTradePathQuote{Path: []string{waypoints[0]}, Directions: []SourceRouteDirection{}}
	for n := 1; n < len(indices); n++ {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		path, directions, cost, err := f.segment(ctx, indices[n-1], indices[n])
		if err != nil {
			return zero, err
		}
		if len(path)-1 > (1<<20)-len(quote.Path) {
			return zero, fmt.Errorf("trade path exceeds bound")
		}
		for _, index := range path[1:] {
			quote.Path = append(quote.Path, f.cells[index].id)
		}
		quote.Directions = append(quote.Directions, directions...)
		quote.Cost += cost // source float accumulator, including waypoint boundaries
	}
	// GeneratePath uses int(total_float * double CARAVAN_COEF + .5), NOT ceil.
	transport := float64(quote.Cost)*f.coefficient + .5
	if math.IsNaN(transport) || math.IsInf(transport, 0) || transport < 0 || transport > math.MaxInt32 {
		return zero, fmt.Errorf("trade transport cost overflow")
	}
	quote.TransportCost = max(1, int(transport))
	return quote, nil
}

type nativeTradeQueueNode struct {
	index int
	cost  float32
	birth uint64
}
type nativeTradePathQueue []nativeTradeQueueNode

func (q nativeTradePathQueue) Len() int { return len(q) }
func (q nativeTradePathQueue) Less(i, j int) bool {
	if q[i].cost != q[j].cost {
		return q[i].cost < q[j].cost
	}
	return q[i].birth < q[j].birth
}
func (q nativeTradePathQueue) Swap(i, j int)   { q[i], q[j] = q[j], q[i] }
func (q *nativeTradePathQueue) Push(value any) { *q = append(*q, value.(nativeTradeQueueNode)) }
func (q *nativeTradePathQueue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}

type nativeTradePredecessor struct {
	index     int
	direction SourceRouteDirection
}

func (f *NativeTradePathfinder) segment(ctx context.Context, start, target int) ([]int, []SourceRouteDirection, float32, error) {
	if start == target {
		return []int{start}, []SourceRouteDirection{}, 0, nil
	}
	distance := map[int]float32{start: 0}
	previous := map[int]nativeTradePredecessor{}
	queue := nativeTradePathQueue{{index: start}}
	heap.Init(&queue)
	var birth uint64
	for queue.Len() > 0 {
		if err := ctx.Err(); err != nil {
			return nil, nil, 0, err
		}
		current := heap.Pop(&queue).(nativeTradeQueueNode)
		if distance[current.index] != current.cost {
			continue
		}
		if current.index == target {
			path := []int{target}
			directions := []SourceRouteDirection{}
			for at := target; at != start; {
				if err := ctx.Err(); err != nil {
					return nil, nil, 0, err
				}
				parent, known := previous[at]
				if !known || len(path) > len(f.cells) {
					return nil, nil, 0, fmt.Errorf("invalid trade predecessor chain")
				}
				path = append(path, parent.index)
				directions = append(directions, parent.direction)
				at = parent.index
			}
			for l, r := 0, len(path)-1; l < r; l, r = l+1, r-1 {
				path[l], path[r] = path[r], path[l]
			}
			for l, r := 0, len(directions)-1; l < r; l, r = l+1, r-1 {
				directions[l], directions[r] = directions[r], directions[l]
			}
			return path, directions, current.cost, nil
		}
		origin := f.cells[current.index]
		for direction, offset := range sourceRouteOffsets {
			x, y := origin.x+offset[0], origin.y+offset[1]
			if f.grid != nil {
				var valid bool
				x, y, valid = f.grid.Normalize(x, y)
				if !valid {
					continue
				}
			}
			next, known := f.coordinates[[2]int{x, y}]
			if !known || next == current.index || !f.cells[next].explored {
				continue
			}
			edge, _ := SourceRouteDirectionCost(SourceRouteDirection(direction))
			cost := current.cost + edge
			if old, known := distance[next]; known && cost >= old {
				continue
			}
			// AI-088: genuine relaxation and no hidden/inadmissible terrain heuristic.
			distance[next] = cost
			previous[next] = nativeTradePredecessor{current.index, SourceRouteDirection(direction)}
			birth++
			heap.Push(&queue, nativeTradeQueueNode{index: next, cost: cost, birth: birth})
		}
	}
	return nil, nil, 0, ErrNativeTradeNoPath
}
