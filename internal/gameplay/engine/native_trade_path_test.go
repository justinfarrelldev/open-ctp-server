package engine

import (
	"context"
	"errors"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"reflect"
	"testing"
)

func exploreNativeRouteGrid(state *State, actor string) {
	for _, tile := range state.Tiles {
		state.Fog = append(state.Fog, FogObservation{PlayerID: actor, TileID: tile.ID, Turn: state.Phase.Turn, Terrain: tile.Terrain})
	}
}
func TestNativeTradePathActualSourceDirectionFloatCostAndWrapOccurrenceRelaxation(t *testing.T) {
	state, _ := nativeRoutesState(t)
	state.Topology = &topology.Grid{Shape: topology.Donut, Width: 1, Height: 2}
	state.Tiles = state.Tiles[:2]
	for n := range state.Tiles {
		state.Tiles[n].X = 0
		state.Tiles[n].Y = n
	}
	exploreNativeRouteGrid(&state, "player-a")
	finder, err := PrepareNativeTradePathfinder(context.Background(), state, "player-a")
	if err != nil {
		t.Fatal(err)
	}
	quote, err := finder.Find(context.Background(), []string{state.Tiles[0].ID, state.Tiles[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	if quote.Cost != 4.75 || quote.TransportCost != 1 || !reflect.DeepEqual(quote.Directions, []SourceRouteDirection{SourceRouteNortheast}) {
		t.Fatal("wrapped duplicate edge was deduped before proper source-direction relaxation", quote)
	}
	for direction := SourceRouteNorth; direction <= SourceRouteSouth; direction++ {
		cost, err := SourceRouteDirectionCost(direction)
		if err != nil {
			t.Fatal(err)
		}
		discounted := direction == SourceRouteNortheast || direction == SourceRouteNorthwest || direction == SourceRouteSoutheast || direction == SourceRouteSouthwest
		if discounted && cost != 4.75 || !discounted && cost != 5 {
			t.Fatal("RECT source-direction conventionA changed", direction, cost)
		}
	}
	same, err := finder.Find(context.Background(), []string{state.Tiles[0].ID, state.Tiles[0].ID})
	if err != nil || same.Cost != 0 || same.TransportCost != 1 || len(same.Path) != 1 || len(same.Directions) != 0 {
		t.Fatal("fixed start/dest invented hop or lost min1", same, err)
	}
}
func TestNativeTradePathExploredOnlyNoHiddenTerrainEnemyRNGOrMutation(t *testing.T) {
	state, _ := nativeRoutesState(t)
	exploreNativeRouteGrid(&state, "player-a")
	before, _ := CanonicalStateJSON(state)
	first, err := FindNativeTradePath(context.Background(), state, "player-a", []string{state.Tiles[0].ID, state.Tiles[len(state.Tiles)-1].ID})
	if err != nil {
		t.Fatal(err)
	}
	other := cloneStateForNormalization(state)
	for n := range other.Tiles {
		other.Tiles[n].Terrain = "hidden-unreadable-terrain"
		other.Tiles[n].NativeEnvironment = nil
	}
	other.Units = append(other.Units, Unit{ID: "hidden-enemy", OwnerID: "player-b", TileID: other.Tiles[1].ID, Attack: 99999})
	second, err := FindNativeTradePath(context.Background(), other, "player-a", []string{state.Tiles[0].ID, state.Tiles[len(state.Tiles)-1].ID})
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatal("path consulted actual terrain/enemy cost/candidate/tie", first, second, err)
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("readonly path burned IDs/resources/caches/RNG")
	}
	state.Fog = nil
	state.Fog = append(state.Fog, FogObservation{PlayerID: "player-a", TileID: state.Tiles[0].ID, Turn: 1})
	if _, err := FindNativeTradePath(context.Background(), state, "player-a", []string{state.Tiles[0].ID, state.Tiles[len(state.Tiles)-1].ID}); !errors.Is(err, ErrNativeTradeNoPath) {
		t.Fatal("unexplored target accepted", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FindNativeTradePath(ctx, state, "player-a", []string{state.Tiles[0].ID, state.Tiles[0].ID}); !errors.Is(err, context.Canceled) {
		t.Fatal("path ignored cancellation", err)
	}
}
