package engine

import (
	"bytes"
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"math"
	"testing"
)

func nativeGoodsWorldState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	profile, err := rules.CompileNativeGoods([]byte("TERRAIN_A { Gold 3 }\nTERRAIN_B { Gold 7 }\nTERRAIN_C { Gold 0 }"), []byte("MIN_GOOD_VALUE 0.01\nMAX_GOOD_VALUE 0.05\n"))
	if err != nil {
		t.Fatal(err)
	}
	return nativePhysicalWorldState(t, func(state *State, rt *rules.RuntimeRules) {
		rt.NativeGoods = profile
		state.Topology = &topology.Grid{Shape: topology.Flat, Width: 5, Height: 1}
		state.Tiles = nil
		for n, good := range []string{"TERRAIN_A", "TERRAIN_A", "TERRAIN_A", "TERRAIN_B", ""} {
			state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprintf("goods-%d", n), X: n, Terrain: rt.Movement.Terrains[0].ID, GoodID: good})
		}
	})
}

// World::ComputeGoodsValues: count/max_count, min+(1-percent)*(max-min).
// An absent good is MAX+1 (1.05), NOT zero or max plus one hundredth.
func TestNativeGoodsGenuineWorldValuesConstructorAndRetainedRestart(t *testing.T) {
	state, _ := nativeGoodsWorldState(t)
	if state.NativeGoodValues == nil {
		t.Fatal("actual world constructor omitted goods values")
	}
	for id, want := range map[string]float64{"TERRAIN_A": .01, "TERRAIN_B": .036666666666666674, "TERRAIN_C": 1.05} {
		got, err := SourceGoodValue(state, id)
		if err != nil || math.Abs(got-want) > 1e-15 {
			t.Fatal(id, got, want, err)
		}
	}
	before, _ := CanonicalStateJSON(state)
	if err := InitializeNativeWorldGoods(context.Background(), &state); err == nil {
		t.Fatal("world values constructor backfilled/reinitialized history")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("repeat constructor mutated world")
	}
	loaded, err := DecodeCanonicalStateJSON(before)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Tiles[0].GoodID = "" // Actual later ClearGoods must NOT rerun ComputeGoodsValues.
	got, err := SourceGoodValue(loaded, "TERRAIN_A")
	if err != nil || got != .01 {
		t.Fatal("query reconstructed value from current map", got, err)
	}
	cloned := cloneStateForNormalization(loaded)
	cloned.NativeGoodValues.Values[0].Value = .02
	if loaded.NativeGoodValues.Values[0].Value != .01 {
		t.Fatal("world values alias trial")
	}
	loaded.NativeGoodValues = nil
	if _, err := SourceGoodValue(loaded, "TERRAIN_A"); err == nil {
		t.Fatal("missing world history became current-map proof")
	}
}

func TestNativeGoodsEmptyDistributionAndDeniedConstructor(t *testing.T) {
	state, _ := nativeGoodsWorldState(t)
	state.NativeGoodValues = nil
	state.Pollution = nil // independent genuinely fresh world-value constructor
	for n := range state.Tiles {
		state.Tiles[n].GoodID = ""
	}
	// Standalone fresh constructor is the SAME leaf, alternative to the world
	// constructor above, not proof of an ordinary existing-map reinitialization.
	if err := InitializeNativeWorldGoods(context.Background(), &state); err != nil {
		t.Fatal(err)
	}
	for _, row := range state.NativeGoodValues.Values {
		if row.Value != 1.05 {
			t.Fatal("empty world divided by max count0", row)
		}
	}
	state.NativeGoodValues = nil
	state.NativeSourcePreflight = true
	if err := InitializeNativeWorldGoods(context.Background(), &state); err == nil {
		t.Fatal("probe created source value history")
	}
	state.NativeSourcePreflight = false
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := InitializeNativeWorldGoods(ctx, &state); err == nil {
		t.Fatal("canceled constructor published")
	}
	if state.NativeGoodValues != nil {
		t.Fatal("denied constructor leaked cache")
	}
}
