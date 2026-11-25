package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func additiveCityFixture(t *testing.T, terrain string) (State, *rules.RuntimeRules) {
	t.Helper()
	s := runtimeStartedState(t)
	r := rules.RuntimeRules{PopulationVersion: rules.SharedPopulationVersion, CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 100, Health: 10}, Movement: rules.RuntimeMovement{CityCenterYieldVersion: rules.AdditiveCityCenterYieldVersion, Configured: true, Terrains: []rules.RuntimeTerrain{{ID: "TERRAIN_DESERT", Cost: 100, Domains: []string{DomainLand}, Food: 2, CityProduction: 15}, {ID: "TERRAIN_MOUNTAIN", Cost: 100, Domains: []string{DomainLand}, Food: 2, Production: 15, CityProduction: 15}}}, Units: []rules.RuntimeUnitDefinition{{ID: "SAMURAI", Domain: DomainLand, Movement: 100, Health: 10, ProductionCost: 460}}, Production: []rules.RuntimeProduction{{ID: "SAMURAI", Kind: ProductionUnit, Cost: 460}, {ID: "PYRAMIDS", Kind: ProductionWonder, Cost: 2160}, {ID: "LYCEUM", Kind: ProductionWonder, Cost: 3240}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := rules.CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.Tiles = []Tile{{ID: "site", Terrain: terrain}}
	workday, wages, rations := 0, 0, 0
	s.Nations[0].Workday = &workday
	s.Nations[0].Wages = &wages
	s.Nations[0].Rations = &rations
	s.Cities = []City{{ID: "home", TileID: "site", OwnerID: "player-a", Population: 1}}
	return s, &compiled
}

func TestAdditiveCityActualProductionEconomicReportsAndDistinctForecasts(t *testing.T) {
	for _, site := range []struct {
		terrain string
		rate    int
		turns   [3]int
	}{{"TERRAIN_DESERT", 15, [3]int{31, 144, 216}}, {"TERRAIN_MOUNTAIN", 30, [3]int{16, 72, 108}}} {
		for n, item := range []ProductionItem{{ID: "SAMURAI", Kind: ProductionUnit, Cost: 460}, {ID: "PYRAMIDS", Kind: ProductionWonder, Cost: 2160}, {ID: "LYCEUM", Kind: ProductionWonder, Cost: 3240}} {
			t.Run(site.terrain+"/"+item.ID, func(t *testing.T) {
				s, _ := additiveCityFixture(t, site.terrain)
				s.Cities[0].Queue = []ProductionItem{item}
				before, err := CanonicalStateJSON(s)
				if err != nil {
					t.Fatal(err)
				}
				inspector, err := NewInspector(s)
				if err != nil {
					t.Fatal(err)
				}
				forecast := inspector.Production("home", "player-a")
				if forecast.Rate == nil || *forecast.Rate != site.rate || forecast.Turns == nil || *forecast.Turns != site.turns[n] {
					t.Fatal("full queue cost/rate estimate collapsed", site, item, forecast)
				}
				report, err := inspector.OwnEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", CityID: "home", Revision: s.Revision, Turn: s.Phase.Turn, RulesHash: s.Rules.ContentHash})
				if err != nil || report == nil || len(report.Cities) != 1 || report.Cities[0].GrossProduction != site.rate || report.Cities[0].NetProduction != site.rate {
					t.Fatal("economic report differs", report, err)
				}
				after, _ := CanonicalStateJSON(s)
				if !bytes.Equal(before, after) {
					t.Fatal("estimate/report changed authority")
				}
				next, err := RecalculateRound(s)
				if err != nil {
					t.Fatal(err)
				}
				if next.Cities[0].StoredProduction != site.rate || next.Cities[0].Yields.Production != site.rate {
					t.Fatal("actual city turn differs from forecast/report", next.Cities[0])
				}
				s.Cities[0].StoredProduction = site.rate
				inspector, err = NewInspector(s)
				if err != nil {
					t.Fatal(err)
				}
				remaining := inspector.Production("home", "player-a")
				if remaining.Turns == nil || *remaining.Turns != site.turns[n]-1 {
					t.Fatal("queue remaining work ignored accumulated production", remaining)
				}
			})
		}
	}
}

func TestAdditiveCityCandidateCostsIgnoreStoredQueueWorkAndRetainDistinctPrices(t *testing.T) {
	s, _ := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	s.Cities[0].StoredProduction = 1000
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	options := inspector.ProductionOptions("home", "player-a", true)
	if options == nil || options.Status != "complete" {
		t.Fatal("candidate choices unavailable", options)
	}
	seen := map[string]int{}
	for _, item := range options.Items {
		seen[item.ID] = item.Cost
	}
	for id, want := range map[string]int{"SAMURAI": 460, "PYRAMIDS": 2160, "LYCEUM": 3240} {
		if seen[id] != want {
			t.Fatal("candidate full cost merged or subtracted active queue stock", id, seen[id], want)
		}
	}
}

func TestImportedCityCentersAndBuildPricesRetainReleasedValues(t *testing.T) {
	runtime, _ := installedOrdinaryRetailRules(t)
	if runtime.Movement.CityCenterYieldVersion != rules.AdditiveCityCenterYieldVersion {
		t.Fatal("actual imported runtime did not select new version")
	}
	for _, site := range []struct {
		id   string
		want int
	}{{"TERRAIN_DESERT", 15}, {"TERRAIN_MOUNTAIN", 30}} {
		yield, err := cityTileYieldAtTile(State{}, Tile{ID: "site", Terrain: site.id}, runtime)
		if err != nil || yield.Production != site.want {
			t.Fatal("actual imported base+city shields differ", site, yield, err)
		}
	}
	for id, want := range map[string]int{"UNIT_SWORDSMAN": 460, "WONDER_PYRAMIDS": 2160, "WONDER_ARISTOTLES_LYCEUM": 3240} {
		definition, known := runtime.ProductionDefinition(id)
		if !known {
			t.Fatal("source item absent", id)
		}
		cost := definition.Cost
		if definition.Kind == ProductionUnit {
			unit, known := runtime.Unit(id)
			if !known {
				t.Fatal(id)
			}
			cost = unit.ProductionCost
		}
		if cost != want {
			t.Fatal("source prices collapsed", id, cost, want)
		}
	}
}

func TestCityCenterProfileZeroRiverOverlaysAndLegacyCompatibility(t *testing.T) {
	s, r := additiveCityFixture(t, "TERRAIN_MOUNTAIN")
	r.Movement.Terrains[1].CityFood = 3
	r.Movement.Terrains[1].CityGold = 4
	r.Movement.Terrains[1].RiverFood = 1
	r.Movement.Terrains[1].RiverProduction = 2
	r.Movement.Terrains[1].RiverGold = 3
	s.Tiles[0].River = true
	s.Overlays = []TileOverlay{{TileID: "site", Kind: "improvement", YieldFood: 2, YieldProduction: 4, YieldGold: 6}, {TileID: "site", Kind: "improvement", Remaining: 1, YieldProduction: 999}}
	value, err := cityTileYieldAtTile(s, s.Tiles[0], r)
	if err != nil || value.Food != 8 || value.Production != 36 || value.Gold != 13 {
		t.Fatal("base/city/river/completed improvement order wrong", value, err)
	}
	r.Movement.CityCenterYieldVersion = ""
	old, err := cityTileYieldAtTile(s, s.Tiles[0], r)
	if err != nil || old.Production != 21 || old.Food != 6 {
		t.Fatal("old immutable pin was silently reinterpreted", old, err)
	}
	r.Movement.CityCenterYieldVersion = rules.AdditiveCityCenterYieldVersion
	s.Overlays = nil
	s.Tiles[0].River = false
	r.Movement.Terrains[1] = rules.RuntimeTerrain{ID: "TERRAIN_MOUNTAIN"}
	zero, err := terrainYieldAtTile(s, s.Tiles[0], r)
	if err != nil || zero != (Yield{}) {
		t.Fatal("known zero invented legacy defaults", zero, err)
	}
	r.Movement.Terrains[1].Production = math.MaxInt32
	r.Movement.Terrains[1].CityProduction = 1
	if _, err := cityTileYieldAtTile(s, s.Tiles[0], r); err == nil {
		t.Fatal("source signed yield overflow accepted")
	}
	r.Movement.CityCenterYieldVersion = "unknown"
	if _, err := cityTileYieldAtTile(s, s.Tiles[0], r); err == nil {
		t.Fatal("unknown policy borrowed legacy path")
	}
}

func TestSelectedCityCenterYieldAddsTerrainBaseInsteadOfReplacing(t *testing.T) {
	var r rules.RuntimeRules
	if err := json.Unmarshal([]byte(`{"movement":{"city_center_yield_version":"ctp2-additive-city-center-v1","terrains":[{"id":"TERRAIN_DESERT","production":0,"city_production":15},{"id":"TERRAIN_MOUNTAIN","production":15,"city_production":15}]}}`), &r); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id   string
		want int
	}{{"TERRAIN_DESERT", 15}, {"TERRAIN_MOUNTAIN", 30}} {
		got, err := cityTileYieldAtTile(State{}, Tile{ID: "city", Terrain: tc.id}, &r)
		if err != nil || got.Production != tc.want {
			t.Fatal("released Cell::GetShieldsFromTerrain base+city mismatch", tc.id, got.Production, tc.want, err)
		}
	}
}
