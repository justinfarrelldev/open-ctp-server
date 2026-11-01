package engine

import (
	"context"
	"testing"
)

func TestNativeCellActualDBInsertionFeedsSharedEconomyNotOverlayGuess(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	rt.NativePublicWorks.Records[3].Default.Food = 3
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	i := &NativeEconomicInspector{state: s, runtime: rt, effectiveTerrain: map[string]string{}, overlays: map[string][]TileOverlay{"t0": {{Kind: "improvement", Remaining: 0, YieldFood: 999}}}}
	got, err := i.cellYield(s.Tiles[0], false)
	if err != nil || got.Food != 3 {
		t.Fatal("source DB road not actual economic authority", got, err)
	}
	annual := &nativeAnnualContext{state: &s, inspector: i, cityTiles: map[string]bool{}}
	*s.Tiles[0].NativeEnvironment.TerrainMoveCost = 73
	cost, err := annual.capitalCellCost(0)
	if err != nil || cost != 73 {
		t.Fatal("capital path recomputed instead of source cached cost", cost, err)
	}
	s.Tiles[0].NativeCellObjects = nil
	if _, err := i.cellYield(s.Tiles[0], false); err == nil {
		t.Fatal("missing DB history substituted flat overlays")
	}
}
