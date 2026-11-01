package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"testing"
)

func TestNativeCityGoodsWrappedPositionsNotDeduplicatedOrScaled(t *testing.T) {
	state := nativeCityGoodsState(t)
	state.Topology.Shape = topology.Donut
	state.Tiles[2].GoodID = "TERRAIN_B"
	state.Tiles[3].GoodID = ""
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	goods, err := inspector.collectGoods(context.Background(), state.Cities[0], 1)
	if err != nil {
		t.Fatal(err)
	}
	// Source rectangle IntRadius1 visits three rows even on height1. Three
	// occurrences each of center A/partial B are real callback multiplicity.
	if goods.Resources[0].Collecting != 3 || goods.Resources[1].Collecting != 3 {
		t.Fatal("source wrapped positions deduplicated/scaled", goods)
	}
	if state.Cities[0].NativeEconomy.Goods.Resources[0].Collecting != 1 {
		t.Fatal("pure resource calculation published")
	}
}

func TestNativeCityGoodsCollectsOwnedRectangleOutsideYieldCircle(t *testing.T) {
	state := nativeCityGoodsState(t)
	// Pure geometry fixture: physical population30 can own this corner, while
	// seven terrain workers select the partial IntRadius2/SquaredRadius5 ring.
	state.Cities[0].Population = 30
	state.Cities[0].Specialists = map[string]int{"POP_SCIENTIST": 23}
	state.Cities[0].TileID = "center"
	state.Topology = &topology.Grid{Shape: topology.Flat, Width: 5, Height: 5}
	state.Tiles = nil
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			id := fmt.Sprintf("cell-%d-%d", x, y)
			if x == 2 && y == 2 {
				id = "center"
			}
			good := ""
			if x == 4 && y == 4 {
				good = "TERRAIN_B"
			}
			state.Tiles = append(state.Tiles, Tile{ID: id, X: x, Y: y, Terrain: "TERRAIN_PLAINS", GoodID: good, InfluenceCityID: "home", OwnerID: "player-a"})
		}
	}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	goods, err := inspector.collectGoods(context.Background(), state.Cities[0], 7)
	if err != nil {
		t.Fatal(err)
	}
	if goods.Resources[1].Collecting != 1 {
		t.Fatal("goods incorrectly used yield circle/dedup display list", goods)
	}
}

func TestNativeCityGoodsPureComputationRejectsUnknownScopeAndCanceledContext(t *testing.T) {
	state := nativeCityGoodsState(t)
	state.Tiles[1].InfluenceCityID = ""
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inspector.collectGoods(context.Background(), state.Cities[0], 1); err == nil {
		t.Fatal("unknown influence granted resources")
	}
	state = nativeCityGoodsState(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before, _ := CanonicalStateJSON(state)
	if err := AdvanceNativeEconomyPlayerYear(ctx, &state, "player-a"); err == nil {
		t.Fatal("canceled actual callback succeeded")
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("canceled callback published supply")
	}
}

func TestNativeCityGoodsMissingHistoryAndProbeRollBackWholeYear(t *testing.T) {
	for _, probe := range []bool{false, true} {
		state := nativeCityGoodsState(t)
		state.NativeSourcePreflight = probe
		if !probe {
			state.Cities[0].NativeEconomy.Goods = nil
		}
		before, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err == nil {
			t.Fatal("missing/probe history published actual collection", probe)
		}
		after, err := json.Marshal(state)
		if err != nil || !bytes.Equal(before, after) || state.NativeSourcePreflight != probe {
			t.Fatal("rejected collection year published state/RNG/earlier callbacks", probe, err)
		}
	}
}

func TestNativeCityGoodsCollectOnlyChangesCollecting(t *testing.T) {
	state := nativeCityGoodsState(t)
	// Pure kernel independence: actual route callbacks will author these other
	// counters; collection itself may not reset buying or selling.
	state.Cities[0].NativeEconomy.Goods.Resources[0].Buying = 2
	state.Cities[0].NativeEconomy.Goods.Resources[0].Selling = 3
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.collectGoods(context.Background(), state.Cities[0], 1)
	if err != nil {
		t.Fatal(err)
	}
	if result.Resources[0].Buying != 2 || result.Resources[0].Selling != 3 || result.Resources[0].Collecting != 1 {
		t.Fatal("collecting reset independent route counters", result)
	}
}

func TestNativeCityGoodsClosedCounterCodecAndBindings(t *testing.T) {
	for _, raw := range []string{`{"version":"ctp2-source-city-goods-v1","resources":null}`, `{"version":"ctp2-source-city-goods-v1","resources":[],"resources":[]}`, `{"version":"ctp2-source-city-goods-v1","resources":[{"id":"A","collecting":0,"buying":0}]}`, `{"version":"ctp2-source-city-goods-v1","resources":[{"id":"A","collecting":0,"buying":0,"selling":0,"private":true}]}`} {
		var p NativeCityGoods
		if err := json.Unmarshal([]byte(raw), &p); err == nil {
			t.Fatal("ambiguous/missing counter accepted", raw)
		}
	}
	for _, edit := range []func(*NativeCityGoods){func(p *NativeCityGoods) { p.Resources[0].Collecting = -1 }, func(p *NativeCityGoods) { p.Resources[1].ID = "TERRAIN_A" }, func(p *NativeCityGoods) { p.Resources = nil }} {
		state := nativeCityGoodsState(t)
		edit(state.Cities[0].NativeEconomy.Goods)
		if err := ValidateState(state); err == nil {
			t.Fatal("invalid resource counter binding admitted")
		}
	}
}

func TestNativeCityGoodsActualProductionJSONBRestart(t *testing.T) {
	state := nativeCityGoodsState(t)
	state.Tiles[2].GoodID = "TERRAIN_B"
	state.Tiles[3].GoodID = ""
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	db := nativeSourceTEMPDatabase(t)
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TEMP TABLE native_city_goods(state JSONB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO native_city_goods VALUES($1::jsonb)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	var persisted []byte
	if err := db.Get(&persisted, `SELECT state::text FROM native_city_goods`); err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(persisted)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Tiles[2].GoodID = ""
	rows, err := OwnNativeCityGoods(loaded, "home", "player-a")
	if err != nil || rows[1].Collecting != 1 {
		t.Fatal("SQL load/query reconstructed current goods", rows, err)
	}
}
