package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// terrainutil_GetBestRoad chooses the LAST equal-cost CURRENT applicable road
// in source row order, using the actual owner's enabling advance. City SetRoad
// directly inserts it, with no PW purchase, RNG, IDs or controller advantage.
func TestNativeCitySetRoadLastEqualSourceRowAndActualAdvance(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	rt.NativePublicWorks.Records[3].Default.MovementCost = new(int)
	*rt.NativePublicWorks.Records[3].Default.MovementCost = 25
	rt.NativePublicWorks.Records[4].Default.EnableAdvance = "REQUIRED"
	// This source row does NOT exclude itself: the later call is the duplicate
	// early-return path, not a genuine self-excluding remove+new insertion.
	rt.NativePublicWorks.Records[4].Excludes = 0
	p, err := prepareNativeCellObjects(&s, rt)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.bestRoad(context.Background(), "t0", "player-a")
	if err != nil || id != "ROAD" {
		t.Fatal(id, err)
	}
	s.Nations[0].Advances = append(s.Nations[0].Advances, "REQUIRED")
	// The context is snapshot-bound; prepare once AFTER the source acquisition.
	p, err = prepareNativeCellObjects(&s, rt)
	if err != nil {
		t.Fatal(err)
	}
	id, err = p.bestRoad(context.Background(), "t0", "player-a")
	if err != nil || id != "TUNNEL" {
		t.Fatal("last equal did not win", id, err)
	}
	beforeGold, beforePW := s.Nations[0].Gold, s.Nations[0].PublicWorks
	if err := p.setCityRoad(context.Background(), "t0", "player-a"); err != nil {
		t.Fatal(err)
	}
	if s.Nations[0].Gold != beforeGold || s.Nations[0].PublicWorks != beforePW || !s.Tiles[0].NativeEnvironment.Categories.CanalTunnel {
		t.Fatal("free source city road used purchase path or no actual insert")
	}
	// Duplicate retained identity must NOT resurrect an actually cleared canal.
	if err := setSourceCellEnvironment(&s, 0, rules.NativeMoveSea|rules.NativeMoveShallowWater, true); err != nil {
		t.Fatal(err)
	}
	if err := p.setCityRoad(context.Background(), "t0", "player-a"); err != nil {
		t.Fatal(err)
	}
	if !s.Tiles[0].NativeEnvironment.CanalTunnelCleared || s.Tiles[0].NativeEnvironment.Categories.CanalTunnel {
		t.Fatal("duplicate early return resurrected canal")
	}
}

func TestNativeCellTradeCallbacksShareMixedOrderAndLastMemberBit(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	ctx := context.Background()
	s.TradeRoutes = []TradeRoute{{ID: "z-route"}, {ID: "a-route"}}
	if err := insertNativeCellDBImprovement(ctx, &s, rt, "t0", "KEEP"); err != nil {
		t.Fatal(err)
	}
	if err := InsertNativeCellTradeRoute(ctx, &s, rt, "t0", "z-route"); err != nil {
		t.Fatal(err)
	}
	if err := insertNativeCellDBImprovement(ctx, &s, rt, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	if err := InsertNativeCellTradeRoute(ctx, &s, rt, "t0", "a-route"); err != nil {
		t.Fatal(err)
	}
	want := []NativeCellObject{{Kind: NativeCellObjectDBImprovement, ID: "KEEP"}, {Kind: NativeCellObjectTradeRoute, ID: "z-route"}, {Kind: NativeCellObjectDBImprovement, ID: "ROAD"}, {Kind: NativeCellObjectTradeRoute, ID: "a-route"}}
	if !reflect.DeepEqual(s.Tiles[0].NativeCellObjects.Objects, want) {
		t.Fatal("mixed object source order lost")
	}
	if err := InsertNativeCellTradeRoute(ctx, &s, rt, "t0", "z-route"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Tiles[0].NativeCellObjects.Objects, want) {
		t.Fatal("IsPresent route moved to tail")
	}
	if err := DeleteNativeCellTradeRoute(ctx, &s, rt, "t0", "z-route"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Movement&rules.NativeMoveTrade == 0 {
		t.Fatal("nonlast route cleared Trade")
	}
	if err := RecalculateSourceCellEnvironment(&s, rt, "t0"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Movement&rules.NativeMoveTrade == 0 {
		t.Fatal("CalcMovementType forgot real mixed route")
	}
	if err := DeleteNativeCellTradeRoute(ctx, &s, rt, "t0", "a-route"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Movement&rules.NativeMoveTrade != 0 {
		t.Fatal("last route retained Trade")
	}
	before, _ := json.Marshal(s)
	if err := DeleteNativeCellTradeRoute(ctx, &s, rt, "t1", "z-route"); err != nil {
		t.Fatal("safe empty deletion", err)
	}
	after, _ := json.Marshal(s)
	if !bytes.Equal(before, after) {
		t.Fatal("empty deletion changed other objects")
	}
}

func TestNativeCellTerrainImprovementActualCallbacksNotRemainingGuess(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	ctx := context.Background()
	s.Overlays = []TileOverlay{{ID: "pending", TileID: "t0", Kind: "improvement", ImprovementID: "ROAD", Remaining: 0}}
	// Remaining0 alone must not become a DB identity or source object.
	if len(s.Tiles[0].NativeCellObjects.Objects) != 0 {
		t.Fatal("completed overlay invented object history")
	}
	if err := InsertNativeCellTerrainImprovement(ctx, &s, rt, "t0", "pending"); err != nil {
		t.Fatal(err)
	}
	if !s.Tiles[0].NativeEnvironment.Categories.HasImprovement {
		t.Fatal("actual InsertImprovement missing bit")
	}
	if err := DeleteNativeCellTerrainImprovement(ctx, &s, rt, "t0", "pending"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Categories.HasImprovement || len(s.Tiles[0].NativeCellObjects.Objects) != 0 {
		t.Fatal("RemoveImprovement missing stable delete/last clear")
	}
	if err := insertNativeCellDBImprovement(ctx, &s, rt, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Categories.HasImprovement {
		t.Fatal("DB insertion forged live construction flag")
	}
}
