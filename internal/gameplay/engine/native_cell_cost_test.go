package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Cell::SetEnv calls CalcTerrainMoveCost; the duplicate-prefix return does not.
// This cache is not reconstructed by a query/decoder from retained DB objects.
func TestNativeCellInsertRoadCalcTerrainMoveCostRetainsDuplicatePrefixCache(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	ctx := context.Background()
	if s.Tiles[0].NativeEnvironment.TerrainMoveCost == nil || *s.Tiles[0].NativeEnvironment.TerrainMoveCost != 100 {
		t.Fatal("genuine cell terrain-cost cache missing")
	}
	p, err := prepareNativeCellObjects(&s, rt)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.insertDBImprovement(ctx, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	if *s.Tiles[0].NativeEnvironment.TerrainMoveCost != 25 {
		t.Fatal("road SetEnv did not recalc absolute source min")
	}
	if cost, ok := terrainCost(s, rt, "t0"); !ok || cost != 25 {
		t.Fatal("ordinary MOVE did not use actual cell cache", cost, ok)
	}
	// Rebind no rules: literal state mutation models an already-retained old cache.
	// Duplicate early return keeps it, even if the higher slot is excluded.
	tile := &s.Tiles[0]
	*tile.NativeEnvironment.TerrainMoveCost = 77
	tile.NativeCellObjects.Objects = append(tile.NativeCellObjects.Objects, NativeCellObject{Kind: NativeCellObjectDBImprovement, ID: "ERASE"})
	rt.NativePublicWorks.Records[3].Excludes = 4
	if err := p.insertDBImprovement(ctx, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	if *s.Tiles[0].NativeEnvironment.TerrainMoveCost != 77 || len(s.Tiles[0].NativeCellObjects.Objects) != 1 {
		t.Fatal("duplicate discarded prefix or illegally recalculated cache")
	}
	if err := p.recalculateTerrainMoveCost(ctx, "t0"); err != nil {
		t.Fatal(err)
	}
	if *s.Tiles[0].NativeEnvironment.TerrainMoveCost != 25 {
		t.Fatal("real Complete CalcTerrainMoveCost callback missing")
	}
}

func TestNativeCellCurrentEffectDoesNotResurrectClearedCanalOrRoad(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	ctx := context.Background()
	if err := insertNativeCellDBImprovement(ctx, &s, rt, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	if err := insertNativeCellDBImprovement(ctx, &s, rt, "t0", "TUNNEL"); err != nil {
		t.Fatal(err)
	}
	// Actual new terrain has NO applicable effect on these retained DB records.
	rt.NativeConnectivity.Terrains[0].Movement = rules.NativeMoveSea
	for n := range rt.NativePublicWorks.Records {
		rt.NativePublicWorks.Records[n].Default = nil
	}
	if err := setSourceCellEnvironment(&s, 0, rules.NativeMoveSea, true); err != nil {
		t.Fatal(err)
	}
	if err := RecalculateSourceCellEnvironment(&s, rt, "t0"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Movement != rules.NativeMoveSea || s.Tiles[0].NativeEnvironment.Categories.CanalTunnel || !s.Tiles[0].NativeEnvironment.CanalTunnelCleared {
		t.Fatal("retained stale road/canal resurrected current permission")
	}
	if len(s.Tiles[0].NativeCellObjects.Objects) != 2 {
		t.Fatal("actual clear blanket-deleted DB identities")
	}
}
