package visibility

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestViewerSettlementFactsExposeOwnedStaticCityRadiiAndScores(t *testing.T) {
	// Original SettleMap::HandleCityGrowth reads city-size IntRadius. Those are
	// public rules, not hidden live geography, and must survive owned viewer DTOs.
	runtime := rules.RuntimeRules{CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 1, Health: 1}, Units: []rules.RuntimeUnitDefinition{{ID: "UNIT_TEST", Domain: engine.DomainLand, Movement: 1, Health: 1}}, Production: []rules.RuntimeProduction{{ID: "UNIT_TEST", Kind: "unit"}}, CityTerritory: &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, BorderIntRadius: 1, BorderSquaredRadius: 1, Sizes: []rules.RuntimeCityInfluenceSize{{ID: "small", Population: 0, IntRadius: 0, SquaredRadius: 0}, {ID: "grown", Population: 20, IntRadius: 2, SquaredRadius: 4}}}, Movement: rules.RuntimeMovement{Configured: true, SettlementScoreVersion: rules.CellSettlementScoreVersion, Terrains: []rules.RuntimeTerrain{{ID: engine.TerrainPlains, Cost: 100, Domains: []string{engine.DomainLand}, StartScore: 10, CityStartScore: 7}, {ID: engine.TerrainForest, Cost: 100, Domains: []string{engine.DomainLand}, StartScore: 5}}}}
	state := projectionStateWithRuntime(t, runtime)
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if projection.Rules == nil || projection.Rules.CityTerritory == nil || projection.Rules.CityTerritory.SizeForPopulation(2).IntRadius != 2 {
		t.Fatal("public city-size rules missing")
	}
	if score, known := projection.Rules.Movement.CellSettlementScore(engine.TerrainPlains, true, false, false); !known || score != 17 {
		t.Fatal("versioned score coefficients missing")
	}
	projection.Rules.CityTerritory.Sizes[1].IntRadius = 99
	other, err := Project(state, "a")
	if err != nil || other.Rules.CityTerritory.Sizes[1].IntRadius != 2 {
		t.Fatal("viewer rules alias canonical/cache city sizes")
	}
	legacy, err := Project(fixtureState(), "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("city_territory")) || bytes.Contains(raw, []byte("settlement_score_version")) {
		t.Fatal("legacy absent rule pins gained new policy data")
	}
}
