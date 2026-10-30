package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
)

func TestNativeEconomyPreparedConcurrentReadOnlyQuotesAndCanceledPublication(t *testing.T) {
	state, _ := nativeEconomyState(t)
	before, _ := CanonicalStateJSON(state)
	inspector, _ := NewInspector(state)
	request := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := inspector.OwnNativeEconomicForecast(ctx, request); err == nil || inspector.nativeEconomy != nil {
		t.Fatal("cancelled native preparation published cache")
	}
	var workers sync.WaitGroup
	for n := 0; n < 8; n++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for turn := 0; turn < 5; turn++ {
				quote, err := inspector.OwnNativeEconomicForecast(context.Background(), request)
				if err != nil || quote == nil || *quote.Cities[0].NativeMetrics.GrossProduction != 12 {
					t.Error("concurrent native quote changed", err)
					return
				}
				*quote.Cities[0].NativeMetrics.Happiness = 999
				quote.Cities[0].Specialists["POP_SLAVE"] = 999
			}
		}()
	}
	workers.Wait()
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("native readonly/concurrent probe changed source state")
	}
}

func TestNativeEconomyPrivateForeignChangesDoNotChangeOwnMetrics(t *testing.T) {
	state, _ := nativeEconomyState(t)
	first, _ := NewInspector(state)
	req := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"}
	own, err := first.OwnNativeEconomicForecast(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	state.Tiles = append(state.Tiles, Tile{ID: "hidden", X: 1000, Y: 1000, Terrain: "TERRAIN_PLAINS", OwnerID: "player-b"})
	state.Cities = append(state.Cities, City{ID: "foreign", OwnerID: "player-b", TileID: "hidden", Population: 500, StoredFood: 12345, Happiness: 999})
	state.Nations[1].Gold = 99999
	state.Nations[1].ResearchProgress = 88888
	state.Units = append(state.Units, Unit{ID: "foreign", OwnerID: "player-b", TileID: "hidden", Attack: 9999})
	second, _ := NewInspector(state)
	changed, err := second.OwnNativeEconomicForecast(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(own)
	b, _ := json.Marshal(changed)
	if !bytes.Equal(a, b) {
		t.Fatal("foreign private census changed own native forecast")
	}
}

func TestNativeEconomyPreparedQueryAllocationsIndependentOfUnrelatedMap(t *testing.T) {
	measure := func(extra int) float64 {
		state, _ := nativeEconomyState(t)
		for n := 0; n < extra; n++ {
			state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprintf("unrelated-%d", n), X: n + 1000, Y: 1000, Terrain: "TERRAIN_PLAINS"})
		}
		inspector, err := NewInspector(state)
		if err != nil {
			t.Fatal(err)
		}
		req := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, CityID: "home"}
		if _, err := inspector.OwnNativeEconomicForecast(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		return testing.AllocsPerRun(3, func() {
			quote, err := inspector.OwnNativeEconomicForecast(context.Background(), req)
			if err != nil || quote == nil {
				panic("prepared native query failed")
			}
		})
	}
	small, large := measure(0), measure(100000)
	if large > small+5 {
		t.Fatalf("per-probe map/table rebuild: small%.0f large%.0f", small, large)
	}
}
