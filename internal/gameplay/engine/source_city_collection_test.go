package engine

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func sourceCollectionFixture(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	s, r := additiveCityFixture(t, "TERRAIN_DESERT")
	r.CityTerritory = &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, BorderIntRadius: 1, BorderSquaredRadius: 2, Sizes: []rules.RuntimeCityInfluenceSize{{ID: "zero", Population: 0}, {ID: "one", Population: 6, IntRadius: 1, SquaredRadius: 2}}, Collection: &rules.RuntimeCityCollection{Version: rules.SourceCityCollectionVersion, CitySizeSHA256: strings.Repeat("a", 64), MaxWorkers: []int{0, 6}}}
	s.Tiles = nil
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			id := string(rune('a' + (y+1)*3 + x + 1))
			terrain := "TERRAIN_MOUNTAIN"
			if x == 0 && y == 0 {
				id = "site"
				terrain = "TERRAIN_DESERT"
			}
			s.Tiles = append(s.Tiles, Tile{ID: id, X: x, Y: y, Terrain: terrain, OwnerID: "player-a", InfluenceCityID: "home"})
		}
	}
	s.Cities[0].Population = 3
	s.Cities[0].StoredFood = 50
	s.Cities[0].Queue = []ProductionItem{{ID: "SAMURAI", Kind: ProductionUnit, Cost: 460}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := rules.CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	return s, &compiled
}
func TestSourceCollectionActualSurroundingsForecastAndProductionWithoutWorkedTiles(t *testing.T) {
	for _, sample := range []struct {
		name        string
		specialists map[string]int
		want        int
	}{{"three-workers", nil, 75}, {"reserved-slave-is-worker", map[string]int{"POP_SLAVE": 1}, 75}, {"specialist-reduces-terrain-workers", map[string]int{"POP_ENTERTAINER": 1}, 55}} {
		t.Run(sample.name, func(t *testing.T) {
			s, _ := sourceCollectionFixture(t)
			s.Cities[0].Specialists = sample.specialists
			before, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			i, err := NewInspector(s)
			if err != nil {
				t.Fatal(err)
			}
			p := i.Production("home", "player-a")
			if p.Rate == nil || *p.Rate != sample.want {
				t.Fatal("surrounding terrain was ignored or slaves/specialists counted incorrectly", p.Rate, sample.want)
			}
			report, err := i.OwnEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", CityID: "home", Revision: s.Revision, Turn: s.Phase.Turn, RulesHash: s.Rules.ContentHash})
			if err != nil || report == nil || len(report.Cities) != 1 || report.Cities[0].NetProduction != sample.want {
				t.Fatal("owner report differs", report, err)
			}
			after, _ := CanonicalStateJSON(s)
			if !bytes.Equal(before, after) {
				t.Fatal("read-only collection changed authority")
			}
			next, err := RecalculateRound(s)
			if err != nil {
				t.Fatal(err)
			}
			if next.Cities[0].StoredProduction != sample.want || next.Cities[0].Yields.Production != sample.want {
				t.Fatal("actual production differs", next.Cities[0].StoredProduction, next.Cities[0].Yields.Production, sample.want)
			}
		})
	}
}

func TestSourceCollectionReservesSlaveAssignmentWithoutSharedForecastProfile(t *testing.T) {
	s, r := sourceCollectionFixture(t)
	r.PopulationVersion = ""
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*r)
	if err != nil {
		t.Fatal(err)
	}
	s.Rules = RulesPin{Version: r.CompatibilityVersion, Definitions: raw, ContentHash: hash}
	s.Cities[0].Specialists = map[string]int{"POP_SLAVE": 1}
	if err := runtimeApplyExpectError(t, s, "player-a", CommandSetSpecialists, SetSpecialistsPayload{CityID: "home"}); err == nil {
		t.Fatal("selected collection allowed a specialist order to erase a reserved terrain worker")
	}
}
