package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativePipelineAnnualContextReadsActualBirthAndLaterWonder(t *testing.T) {
	state, runtime := nativePipelineState(t)
	g := runtime.NativeEconomy.Governments[len(runtime.NativeEconomy.Governments)-1].Values
	g["MartialLawThreshold"] = 80
	g["MartialLawEffect"] = 1
	g["MaxMartialLawUnits"] = 10
	fields, _ := json.Marshal([]rules.RetailRawField{{Key: "IncHappinessEmpire", Values: []string{"2"}}})
	runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "W_LIVE", Kind: ProductionWonder, Cost: 1})
	runtime.NativeEconomy.Wonders = append(runtime.NativeEconomy.Wonders, rules.NativeEconomyAsset{ID: "W_LIVE", Cost: 1, ObsoleteBy: []string{}, RawFields: fields})
	for n := range runtime.Units {
		if runtime.Units[n].ID == "UNIT_WARRIOR" {
			runtime.Units[n].Effects = append(runtime.Units[n].Effects, rules.RuntimeStarterEffect{Kind: EffectExertsMartialLaw})
		}
	}
	repinNativePipeline(t, &state, runtime)
	state.Cities[0].Queue = []ProductionItem{{ID: "UNIT_WARRIOR", Kind: ProductionUnit, Cost: 1}}
	state.Cities[0].StoredProduction = 100
	if err := advancePeaceMovement(&state, runtime); err != nil {
		t.Fatal(err)
	}
	live, err := newNativeAnnualContext(context.Background(), &state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	oldUnits := len(state.Units)
	if err := completeProduction(&state, &state.Cities[0], runtime, live); err != nil {
		t.Fatal(err)
	}
	if len(state.Units) <= oldUnits {
		t.Fatal("actual production failed to birth unit")
	}
	if err := live.afterProduction(); err != nil {
		t.Fatal(err)
	}
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime, live); err != nil {
		t.Fatal(err)
	}
	if state.Cities[0].NativeEconomy.Happiness != 76 {
		t.Fatalf("born unit must exert actual current martiallaw: %+v", state.Cities[0].NativeEconomy)
	}
	// Actual later production changes the shared live slice header/effects; no
	// earlier city's already evaluated callback may be retroactively rewritten.
	state.Cities[0].Queue = []ProductionItem{{ID: "W_LIVE", Kind: ProductionWonder, Cost: 1}}
	state.Cities[0].StoredProduction = 100
	if err := completeProduction(&state, &state.Cities[0], runtime, live); err != nil {
		t.Fatal(err)
	}
	if err := live.afterProduction(); err != nil {
		t.Fatal(err)
	}
	result, err := live.inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || result.Happiness != 78 || state.Cities[0].NativeEconomy.Happiness != 76 {
		t.Fatalf("new wonder must affect later callback only: %+v %v", result, err)
	}
}

func TestNativePipelineAnnualIndexWorkDoesNotMultiplyWorldByCity(t *testing.T) {
	state, runtime := nativePipelineState(t)
	for n := 0; n < 100000; n++ {
		state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprintf("far%d", n), X: 1000 + n, Y: 1000, Terrain: "TERRAIN_PLAINS"})
	}
	if err := advancePeaceMovement(&state, runtime); err != nil {
		t.Fatal(err)
	}
	live, err := newNativeAnnualContext(context.Background(), &state, runtime)
	if err != nil {
		t.Fatal(err)
	}
	indexed := live.indexedTiles
	for n := 0; n < 20; n++ {
		if err := live.afterProduction(); err != nil {
			t.Fatal(err)
		}
		if _, err := live.inspector.City(context.Background(), "home", "player-a", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if live.indexedTiles != indexed || indexed != len(state.Tiles) {
		t.Fatalf("native annual index rescanned world per city: %d vs %d", live.indexedTiles, indexed)
	}
}

// Actual RecalculateRound includes canonical cloning, real city production and
// callbacks, final support and statistics. Additional map memory must not be
// multiplied by the number of cities (not merely a warmed readonly query).
func TestNativePipelineActualWholeRoundMapAllocationScaling(t *testing.T) {
	measure := func(cities, extra int) int64 {
		state, runtime := nativePipelineState(t)
		for n := 1; n < cities; n++ {
			city := state.Cities[0]
			city.ID = fmt.Sprintf("city%03d", n)
			city.TileID = fmt.Sprintf("center%d", n)
			city.NativeEconomy = nil
			state.Tiles = append(state.Tiles, Tile{ID: city.TileID, X: 10 * n, Terrain: "TERRAIN_PLAINS", InfluenceCityID: city.ID, OwnerID: "player-a"})
			state.Cities = append(state.Cities, city)
			if err := initializeNativeCityEconomy(&state, city.ID, runtime); err != nil {
				t.Fatal(err)
			}
		}
		for n := 0; n < extra; n++ {
			state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprintf("unrelated%d", n), X: 100000 + n, Y: 1000, Terrain: "TERRAIN_PLAINS"})
		}
		result := testing.Benchmark(func(b *testing.B) {
			for n := 0; n < b.N; n++ {
				next, err := RecalculateRound(state)
				if err != nil || len(next.Cities) != cities {
					b.Fatal("actual native year failed", err)
				}
			}
		})
		return result.AllocedBytesPerOp()
	}
	one := measure(1, 20000) - measure(1, 100)
	many := measure(20, 20000) - measure(20, 100)
	if one <= 0 || many > one+one/3 {
		t.Fatalf("whole-round world allocation multiplied bycitycount: one%d many%d", one, many)
	}
}
