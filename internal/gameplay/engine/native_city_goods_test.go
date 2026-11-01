package engine

import (
	"bytes"
	"context"
	"testing"
)

func nativeCityGoodsState(t *testing.T) State {
	t.Helper()
	state, rt := nativeGoodDistanceState(t)
	state.Cities = []City{{ID: "home", Name: "Home", OwnerID: "player-a", FounderID: "player-a", TileID: "distance-1", Population: 1}}
	for n := range state.Tiles {
		state.Tiles[n].InfluenceCityID = "home"
		state.Tiles[n].OwnerID = "player-a"
	}
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestNativeCityGoodsActualFreshCenterOnlyAndOwnedRead(t *testing.T) {
	state := nativeCityGoodsState(t)
	rows, err := OwnNativeCityGoods(state, "home", "player-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].ID != "TERRAIN_A" || rows[0].Collecting != 1 || rows[1].Collecting != 0 || rows[0].Buying != 0 || rows[0].Selling != 0 {
		t.Fatal("constructor guessed radius/display supply", rows)
	}
	rows[0].Collecting = 999
	own, err := OwnNativeCityGoods(state, "home", "player-a")
	if err != nil || own[0].Collecting != 1 {
		t.Fatal("resource getter aliases canonical cache", own, err)
	}
	if foreign, err := OwnNativeCityGoods(state, "home", "player-b"); err != nil || foreign != nil {
		t.Fatal("foreign private supply exposed", foreign, err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	restored.Tiles[1].GoodID = ""
	own, err = OwnNativeCityGoods(restored, "home", "player-a")
	if err != nil || own[0].Collecting != 1 {
		t.Fatal("load/query rebuilt historical supply", own, err)
	}
	clone := cloneStateForNormalization(restored)
	clone.Cities[0].NativeEconomy.Goods.Resources[0].Collecting = 2
	if restored.Cities[0].NativeEconomy.Goods.Resources[0].Collecting != 1 {
		t.Fatal("resource counters alias trial")
	}
	restored.Cities[0].NativeEconomy.Goods = nil
	if _, err := OwnNativeCityGoods(restored, "home", "player-a"); err == nil {
		t.Fatal("missing supply became guessed current0")
	}
}

func TestNativeCityGoodsProductionCollectionAndPureForecast(t *testing.T) {
	state := nativeCityGoodsState(t)
	state.Tiles[2].GoodID = "TERRAIN_B"
	state.Tiles[3].GoodID = ""
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inspector.City(context.Background(), "home", "player-a", nil, nil); err != nil {
		t.Fatal(err)
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatal("projected science/yield changed actual supply", err)
	}
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	rows, err := OwnNativeCityGoods(state, "home", "player-a")
	if err != nil {
		t.Fatal(err)
	}
	// B is in the actual partial ring adjacent to the center. One partial
	// worker still collects its INTEGER resource, not a utilization fraction.
	if rows[0].Collecting != 1 || rows[1].Collecting != 1 {
		t.Fatal("production failed actual influence collection", rows)
	}
	before, _ := CanonicalStateJSON(state)
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err == nil {
		t.Fatal("repeated collection year allowed")
	}
	after, _ = CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("repeat source year published counters")
	}
}
