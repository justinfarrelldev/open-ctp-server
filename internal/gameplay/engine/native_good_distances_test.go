package engine

import (
	"bytes"
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"testing"
)

func nativeGoodDistanceState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	_, cellRuntime := nativeCellObjectsFixture(t)
	profile, err := rules.CompileNativeGoods([]byte("TERRAIN_A { Gold 3 } TERRAIN_B { Gold 7 } TERRAIN_C { Gold 0 }"), []byte("MIN_GOOD_VALUE 0.01\nMAX_GOOD_VALUE 0.05\n"))
	if err != nil {
		t.Fatal(err)
	}
	return nativePhysicalWorldState(t, func(state *State, rt *rules.RuntimeRules) {
		rt.NativeGoods = profile
		rt.NativeCellObjectsVersion = cellRuntime.NativeCellObjectsVersion
		rt.NativePublicWorks = cellRuntime.NativePublicWorks
		rt.NativeConnectivity.Improvements = cellRuntime.NativeConnectivity.Improvements
		rt.TerrainImprovements = cellRuntime.TerrainImprovements
		state.Topology = &topology.Grid{Shape: topology.Flat, Width: 5, Height: 1}
		state.Tiles = nil
		for n, good := range []string{"", "TERRAIN_A", "", "TERRAIN_B", ""} {
			state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprintf("distance-%d", n), X: n, Terrain: "TERRAIN_PLAINS", GoodID: good})
		}
	})
}

func TestNativeGoodDistancesActualCostsPreparedOwnershipAndLiterals(t *testing.T) {
	state, _ := nativeGoodDistanceState(t)
	for n, cost := range []int{10, 20, 30, 40, 50} {
		*state.Tiles[n].NativeEnvironment.TerrainMoveCost = cost
	}
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareNativeGoodDistances(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	distances, err := prepared.Find(context.Background(), "distance-0")
	if err != nil {
		t.Fatal(err)
	}
	if distances[0].Cost != 30 || distances[1].Cost != 100 || distances[2].Cost != 0 {
		t.Fatal("not source-inclusive node costs/known absence", distances)
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("distance quote mutated history")
	}
	state.Tiles[1].GoodID = ""
	*state.Tiles[0].NativeEnvironment.TerrainMoveCost = 999
	distances[0].Cost = 999
	again, err := prepared.Find(context.Background(), "distance-0")
	if err != nil || again[0].Cost != 30 {
		t.Fatal("prepared source arrays/results alias caller", again, err)
	}
}

func TestNativeGoodDistancesChangedGoodsCannotConsumeOldPresenceHitCounter(t *testing.T) {
	state, _ := nativeGoodDistanceState(t)
	// Initial A/B world values stay retained. An actual later C at the source
	// must not consume one of the old A/B hit slots and hide farther B.
	state.Tiles[0].GoodID = "TERRAIN_C"
	prepared, err := PrepareNativeGoodDistances(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	distances, err := prepared.Find(context.Background(), "distance-0")
	if err != nil {
		t.Fatal(err)
	}
	if distances[0].Cost != 200 || distances[1].Cost != 400 || distances[2].Cost != 100 {
		t.Fatal("old global presence ended current search", distances)
	}
	state.Tiles[3].GoodID = ""
	prepared, err = PrepareNativeGoodDistances(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	distances, err = prepared.Find(context.Background(), "distance-0")
	if err != nil || distances[1].Cost != 0 {
		t.Fatal("legitimate current absence is not assertion/failure", distances, err)
	}
}

func TestNativeGoodDistancesRejectUnknownCostsAndCanceledReads(t *testing.T) {
	state, _ := nativeGoodDistanceState(t)
	state.Tiles[0].NativeEnvironment.TerrainMoveCost = nil
	if _, err := PrepareNativeGoodDistances(context.Background(), state); err == nil {
		t.Fatal("unknown cost borrowed terrain definition")
	}
	state, _ = nativeGoodDistanceState(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PrepareNativeGoodDistances(ctx, state); err == nil {
		t.Fatal("canceled prepare succeeded")
	}
	prepared, err := PrepareNativeGoodDistances(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepared.Find(ctx, "distance-0"); err == nil {
		t.Fatal("canceled search succeeded")
	}
}
