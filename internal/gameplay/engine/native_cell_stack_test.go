package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeCellSourceStackConsumesSoleRetainedTradeCache(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "trade-mover", "player-a", "t0", 0)
	s.Units[0].TypeID = rt.Units[0].ID
	rt.Units[0].Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveTrade}
	s.TradeRoutes = []TradeRoute{{ID: "route"}}
	if err := InsertNativeCellTradeRoute(context.Background(), &s, rt, "t0", "route"); err != nil {
		t.Fatal(err)
	}
	ids, err := SourceCellUnitRoster(s, "t0")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := SourceCellStackCanEnter(s, rt, ids, s.Tiles[0])
	if err != nil || !ok {
		t.Fatal("actual cached Trade stripped into private unknown", ok, err)
	}
}

func TestNativeCellCategoryClearDoesNotGrantRetainedRoadPermission(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	s.Tiles[0].NativeEnvironment.Categories.RoadLevel = 0
	prepared, err := rules.PrepareNativeConnectivity(rt.NativeConnectivity)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := sourceCurrentPermissionImprovements(s, rt, prepared, s.Tiles[0], false)
	if err != nil || len(ids) != 0 {
		t.Fatal("raw cleared category granted stale road", ids, err)
	}
	// Restore actual source category with NO completed overlay. The actual DB
	// record and current effect now suffice, unlike the old overlay-only scanner.
	s.Tiles[0].NativeEnvironment.Categories.RoadLevel = 2
	ids, err = sourceCurrentPermissionImprovements(s, rt, prepared, s.Tiles[0], false)
	if err != nil || len(ids) != 1 || ids[0] != "ROAD" {
		t.Fatal("real DB road not shared current permission", ids, err)
	}
}
