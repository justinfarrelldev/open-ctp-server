package engine

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"reflect"
	"sync"
	"testing"
)

func nativeTradeLine(t *testing.T, length int) (State, []string) {
	t.Helper()
	state, _ := nativeRoutesState(t)
	state.Topology = &topology.Grid{Shape: topology.Flat, Width: 1, Height: length}
	state.Tiles = nil
	state.Fog = nil
	ids := make([]string, length)
	for n := range ids {
		ids[n] = fmt.Sprintf("public-%d", n)
		state.Tiles = append(state.Tiles, Tile{ID: ids[n], X: 0, Y: n})
	}
	exploreNativeRouteGrid(&state, "player-a")
	return state, ids
}

// TradeRouteData::GeneratePath238 converts (source float sum * double coef)+.5
// to int, minimum1. Seven cardinal freight steps35*.04=1.4 rounds to1, not2.
func TestNativeTradePathUsesSourceRoundNearestAndWholeWaypointSequence(t *testing.T) {
	state, ids := nativeTradeLine(t, 9)
	quote, err := FindNativeTradePath(context.Background(), state, "player-a", []string{ids[0], ids[7]})
	if err != nil || quote.Cost != 35 || quote.TransportCost != 1 || !reflect.DeepEqual(quote.Path, ids[:8]) {
		t.Fatal(quote, err)
	}
	quote, err = FindNativeTradePath(context.Background(), state, "player-a", []string{ids[0], ids[3], ids[3], ids[8]})
	if err != nil || quote.Cost != 40 || quote.TransportCost != 2 || !reflect.DeepEqual(quote.Path, ids) || len(quote.Directions) != 8 {
		t.Fatal("waypoint concatenation lost path or rounded per segment", quote, err)
	}
}

func TestNativeTradePathPreparedSnapshotOwnsInputsOutputsAndConcurrentQueries(t *testing.T) {
	state, ids := nativeTradeLine(t, 9)
	finder, err := PrepareNativeTradePathfinder(context.Background(), state, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := finder.Find(context.Background(), []string{ids[0], ids[8]})
	if err != nil {
		t.Fatal(err)
	}
	state.Topology.Height = 1
	state.Tiles[1].ID = "changed"
	state.Tiles[1].Y = 900
	state.Fog = nil
	var wait sync.WaitGroup
	for n := 0; n < 8; n++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			got, err := finder.Find(context.Background(), []string{ids[0], ids[8]})
			if err != nil || !reflect.DeepEqual(got, expected) {
				t.Error("borrowed snapshot or inconsistent concurrent result", got, err)
			}
			if len(got.Path) > 0 {
				got.Path[0] = "caller"
			}
			if len(got.Directions) > 0 {
				got.Directions[0] = SourceRouteNorth
			}
		}()
	}
	wait.Wait()
	again, err := finder.Find(context.Background(), []string{ids[0], ids[8]})
	if err != nil || !reflect.DeepEqual(expected, again) {
		t.Fatal("returned path aliases retained graph", again, err)
	}
}

func TestNativeTradePathTinyWrapAndMissingGeometryNeverInventsHop(t *testing.T) {
	state, ids := nativeTradeLine(t, 2)
	state.Topology = &topology.Grid{Shape: topology.Donut, Width: 1, Height: 2}
	finder, err := PrepareNativeTradePathfinder(context.Background(), state, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	quote, err := finder.Find(context.Background(), []string{ids[0], ids[1], ids[0]})
	if err != nil || quote.Cost != 9.5 || !reflect.DeepEqual(quote.Path, []string{ids[0], ids[1], ids[0]}) || !reflect.DeepEqual(quote.Directions, []SourceRouteDirection{SourceRouteNortheast, SourceRouteNortheast}) {
		t.Fatal(quote, err)
	}
	state.Tiles[1].X = state.Tiles[0].X
	state.Tiles[1].Y = state.Tiles[0].Y
	if _, err := PrepareNativeTradePathfinder(context.Background(), state, "player-a"); err == nil {
		t.Fatal("ambiguous geometry admitted")
	}
	if _, err := SourceRouteDirectionCost(SourceRouteDirection(8)); err == nil {
		t.Fatal("unknown direction acquired freight cost")
	}
	if _, err := finder.Find(nil, []string{ids[0], ids[0]}); err == nil {
		t.Fatal("nil context reached zero-distance success")
	}
}
