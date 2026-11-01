package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
	"sync"
	"testing"
)

func TestNativeGoodDistancesWrapAndConcurrentPreparedReads(t *testing.T) {
	state, _ := nativeGoodDistanceState(t)
	state.Topology.Shape = topology.Donut
	for n, cost := range []int{10, 20, 30, 40, 5} {
		*state.Tiles[n].NativeEnvironment.TerrainMoveCost = cost
	}
	finder, err := PrepareNativeGoodDistances(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for n := 0; n < 8; n++ {
		group.Add(1)
		go func() {
			defer group.Done()
			rows, err := finder.Find(context.Background(), "distance-0")
			if err != nil || rows[0].Cost != 30 || rows[1].Cost != 55 {
				t.Error("tiny wrap direction occurrences/weighted distance", rows, err)
			}
		}()
	}
	group.Wait()
}

func TestNativeGoodDistancesSourceIntegerOverflowReturnsNoPartialArray(t *testing.T) {
	// A bounded larger-than-retail graph must reject source sint32 overflow,
	// never wrap to a cheap/negative distance or publish a partial goods array.
	const size = 65540
	finder := &NativeGoodDistanceFinder{grid: topology.Grid{Shape: topology.Flat, Width: size, Height: 1}, cells: make([]nativeGoodDistanceCell, size), ids: map[string]int{"start": 0}, coordinates: make(map[[2]int]int, size), goods: []string{"A"}, present: 1}
	for n := range finder.cells {
		finder.cells[n] = nativeGoodDistanceCell{x: n, cost: 32767, good: -1}
		finder.coordinates[[2]int{n, 0}] = n
	}
	finder.cells[size-1].good = 0
	rows, err := finder.Find(context.Background(), "start")
	if err == nil || rows != nil {
		t.Fatal("overflow produced source distance", rows, err)
	}
}

func TestNativeCityGoodDistancesTradeValueTruncatesAndRejectsOverflow(t *testing.T) {
	state, rt := nativeGoodDistanceState(t)
	state.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "distance-0", Population: 1}}
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err != nil {
		t.Fatal(err)
	}
	// Pure scalar bounds/rounding tests, not fabricated historical callback proof.
	state.Cities[0].NativeEconomy.GoodDistances.Distances[1].Cost = 349
	value, err := SourceResourceTradeValue(state, "home", "TERRAIN_B")
	if err != nil || value != 3 {
		t.Fatal("trade value rounded instead of source truncation", value, err)
	}
	state.Cities[0].NativeEconomy.GoodDistances.Distances[2].Cost = 2147483647
	if _, err := SourceResourceTradeValue(state, "home", "TERRAIN_C"); err == nil {
		t.Fatal("source int32 overflow wrapped")
	}
}

func TestNativeCityGoodDistancesTradeValueChecksTruncatedIntegerNotFraction(t *testing.T) {
	state, rt := nativeGoodDistanceState(t)
	state.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "distance-0", Population: 1}}
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err != nil {
		t.Fatal(err)
	}
	// 2045222521*1.05=2147483647.0500002, but the source integer is
	// 2147483647 and is representable. Rejecting the fraction narrows its range.
	state.Cities[0].NativeEconomy.GoodDistances.Distances[2].Cost = 2045222521
	if value, err := SourceResourceTradeValue(state, "home", "TERRAIN_C"); err != nil || value != 2147483647 {
		t.Fatal("representable truncated source value denied", value, err)
	}
}

func TestNativeCityGoodDistancesActualCapturePreservesPhysicalArray(t *testing.T) {
	state, rt := nativeGoodDistanceState(t)
	state.Cities = []City{{ID: "home", Name: "Home", OwnerID: "player-a", FounderID: "player-a", TileID: "distance-0", Population: 1}}
	if err := initializeNativeCityEconomyContext(context.Background(), &state, "home", rt); err != nil {
		t.Fatal(err)
	}
	prior := state.Cities[0].NativeEconomy.GoodDistances
	if city, err := captureCityAt(&state, "player-b", "distance-0", rt); err != nil || city != "home" {
		t.Fatal("actual capture callback", city, err)
	}
	if state.Cities[0].NativeEconomy.OwnerID != "player-b" || state.Cities[0].NativeEconomy.GoodDistances == prior {
		t.Fatal("capture failed owner/deep ownership transition")
	}
	state.Tiles[3].GoodID = ""
	if value, err := SourceResourceTradeValue(state, "home", "TERRAIN_B"); err != nil || value != 3 {
		t.Fatal("capture recomputed or discarded retained distance", value, err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCanonicalStateJSON(raw); err != nil {
		t.Fatal("capture distance restart", err)
	}
}

func TestNativeCityGoodDistancesActualOrdinaryJSONBRestart(t *testing.T) {
	state, _ := nativeGoodDistanceState(t)
	appendPhysicalUnit(t, &state, "founder", "player-a", "distance-0", 0)
	state.Units[0].Effects = []Effect{{Kind: EffectSettler}}
	command := fixtureCommand()
	command.Type = CommandFoundCity
	command.Payload = []byte(`{"unit_id":"founder","city_id":"home","name":"Home"}`)
	next, _, _, err := ApplyContext(context.Background(), state, command, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	db := nativeSourceTEMPDatabase(t)
	if _, err := db.Exec(`CREATE TEMP TABLE city_good_distance(state JSONB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO city_good_distance VALUES($1::jsonb)`, string(raw)); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := db.Get(&stored, `SELECT state::text FROM city_good_distance`); err != nil {
		t.Fatal(err)
	}
	loaded, err := DecodeCanonicalStateJSON(stored)
	if err != nil {
		t.Fatal(err)
	}
	if value, err := SourceResourceTradeValue(loaded, "home", "TERRAIN_B"); err != nil || value != 3 {
		t.Fatal("actual JSONB changed retained destination value", value, err)
	}
}
