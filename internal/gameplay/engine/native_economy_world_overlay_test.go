package engine

import (
	"context"
	"testing"
)

func TestNativeWorldCurrentTerrainOverlayYieldsAndAbsoluteCapitalCost(t *testing.T) {
	state, runtime := nativeWorldHistoryState(t)
	state.Overlays = []TileOverlay{{ID: "real-farm", TileID: "a", OwnerID: "player-a", Kind: "improvement", ImprovementID: "TILEIMP_FARMS", YieldFood: 99}, {ID: "real-road", TileID: "a", OwnerID: "player-a", Kind: "improvement", ImprovementID: "TILEIMP_ROAD", MovementCostDelta: 33}}
	inspector, err := newNativeEconomicInspector(state, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	value, err := inspector.cellYield(state.Tiles[0], false)
	if err != nil || value.Food != 40 {
		t.Fatalf("actualsourcefarmfood10 replacedbycapturedflat99: %+v %v", value, err)
	}
	live, err := newNativeAnnualContext(context.Background(), &state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	cost, err := live.capitalCellCost(0)
	if err != nil || cost != 33 {
		t.Fatalf("actualroadabsolute33 treatedasdelta: %d %v", cost, err)
	}
	state.Tiles[0].Terrain = "TERRAIN_WATER_SHALLOW"
	value, err = live.inspector.cellYield(state.Tiles[0], false)
	if err != nil || value.Food != 10 {
		t.Fatalf("retainedfarmidentity keptoldlandbonus underwater: %+v %v", value, err)
	}
	cost, err = live.capitalCellCost(0)
	if err != nil || cost != 100 {
		t.Fatalf("retainedroad keptoldapplicableMoveCost underwater: %d %v", cost, err)
	}
	runtime.NativePublicWorks = nil
	live.inspector.runtime = runtime
	if _, err = live.inspector.cellYield(state.Tiles[0], false); err == nil {
		t.Fatal("missingnativePWprofile fallbacktolegacyflat")
	}
}
