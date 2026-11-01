package visibility

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A synthetic retained-cache model isolates the projection privacy contract.
// Actual callback and TEMP-JSONB production are tested in the source engine
// tests; this model is not a fabricated historical callback certificate.
func nativeStrategicMetricsViewFixture(t *testing.T) engine.State {
	t.Helper()
	set, err := rules.ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	rt, err := rules.CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.NativeStrategicCityMetricsVersion = rules.NativeStrategicCityMetricsVersion
	rt.NativeEconomy = &rules.RuntimeNativeEconomy{Version: rules.NativeEconomyVersionV2, Geometry: rules.NativeEconomyGeometry, ModPolicy: rules.NativeEconomyDefaultMod, Constants: rules.NativeEconomyConstants{BaseWorkday: 1, MaxAbsoluteGrowthRate: 2500}, Pops: []rules.NativeEconomyPop{{ID: "POP"}}, Sizes: []rules.NativeEconomyCitySize{{ID: "ZERO", MaxSurplusFood: 1, BaseMaxPop: 1}}, Governments: []rules.NativeEconomyGovernment{}, Buildings: []rules.NativeEconomyAsset{}, Wonders: []rules.NativeEconomyAsset{}, PipelineVersion: rules.NativeEconomicPipelineV1, PipelineConstants: &rules.NativeEconomicPipelineConstants{BuildingProductionToValueModifier: .5, BaseStarvationProtection: 3, FoodToPollutionCoefficient: 1, DiscoveriesPollutionSizeModifier: .5, DiscoveriesPollutionProductionModifier: .01, PopulationPollutionThreshold: 16, ProductionPollutionThreshold: 200, LocalPollutionLevel: 400, LocalPollutionChance: .0005, AveragePollutionTurns: 5, PollutionForcesAnarchy: 1500}}
	for _, gov := range rt.Governments {
		values := map[string]float64{}
		for _, field := range rules.NativeEconomyGovernmentFields() {
			values[field] = 0
		}
		for _, field := range []string{"HomeDefeatDecay", "HomeDefeatCoef", "OverseasDefeatDecay", "OverseasDefeatCoef"} {
			values[field] = 0
		}
		rt.NativeEconomy.Governments = append(rt.NativeEconomy.Governments, rules.NativeEconomyGovernment{ID: gov.ID, Values: values})
		rt.NativeEconomy.PipelineGovernments = append(rt.NativeEconomy.PipelineGovernments, rules.NativeEconomicPipelineGovernment{ID: gov.ID, PollutionCoefficient: 1})
	}
	filtered := []rules.RuntimeProduction{}
	for _, row := range rt.Production {
		if row.Kind != "building" && row.Kind != "wonder" {
			filtered = append(filtered, row)
		}
	}
	rt.Production = filtered
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state := fixtureState()
	state.Rules = engine.RulesPin{Version: rt.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state.AIControl = &engine.AIControlState{Version: engine.AIControllerVersion, GameID: 44, RulesHash: hash, CatalogHash: strings.Repeat("a", 64)}
	state.Cities, state.Units = nil, nil
	state.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}}
	for _, actor := range []string{"a", "b"} {
		if err := engine.InitializeNativeEconomyPlayer(&state, actor); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"z", "a-city"} {
		state.Cities = append(state.Cities, engine.City{ID: id, OwnerID: "a", TileID: "0,0", Population: 1, NativeEconomy: &engine.NativeCityEconomyState{Version: rules.NativeEconomyVersionV2, OwnerID: "a", CityID: id, RulesHash: hash, CreatedTurn: 1, Turn: 3, Evaluated: true, GrowthRate: -7, GrossGold: 0, Happiness: 73.25}})
		state.Nations[0].NativeEconomy.CityOrder.IDs = append(state.Nations[0].NativeEconomy.CityOrder.IDs, id)
	}
	state.Cities = append(state.Cities, engine.City{ID: "foreign", OwnerID: "b", TileID: "2,0", Population: 1, NativeEconomy: &engine.NativeCityEconomyState{Version: rules.NativeEconomyVersionV2, OwnerID: "b", CityID: "foreign", RulesHash: hash, CreatedTurn: 1, Turn: 3, Evaluated: true, GrowthRate: 998, GrossGold: 999, Happiness: 99.99}})
	state.Nations[1].NativeEconomy.CityOrder.IDs = []string{"foreign"}
	return state
}
func TestNativeStrategicCityMetricsOwnerOnlyProjectionSourceOrderAndLegacyOmission(t *testing.T) {
	state := nativeStrategicMetricsViewFixture(t)
	before, _ := engine.CanonicalStateJSON(state)
	p, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	if p.Rules.NativeStrategicCityMetricsVersion != rules.NativeStrategicCityMetricsVersion {
		t.Fatal("profile not advertised")
	}
	own := p.NativeStrategicCityMetrics
	if own == nil || len(own.Cities) != 2 || own.Cities[0].ID != "z" || own.Cities[1].ID != "a-city" || own.Cities[0].CacheTurn == nil || *own.Cities[0].CacheTurn != 3 || *own.Cities[0].Metrics.Happiness != 73.25 || *own.Cities[0].Metrics.GrossGold != 0 || own.Cities[0].Metrics.Value != nil {
		t.Fatal("owner source metric/provenance lost", own)
	}
	raw, _ := json.Marshal(own)
	state.Cities[2].NativeEconomy.GrossGold = 777777
	state.Cities[2].NativeEconomy.Happiness = -777
	current, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	other, _ := json.Marshal(current.NativeStrategicCityMetrics)
	if !bytes.Equal(raw, other) {
		t.Fatal("foreign private metrics changed owner values")
	}
	*own.Cities[0].Metrics.Happiness = 123
	again, err := Project(state, "a")
	if err != nil || *again.NativeStrategicCityMetrics.Cities[0].Metrics.Happiness != 73.25 {
		t.Fatal("projected pointer aliases canonical state", err)
	}
	if before == nil {
		t.Fatal("invalid boundary fixture")
	}
	var rt rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &rt); err != nil {
		t.Fatal(err)
	}
	rt.NativeStrategicCityMetricsVersion = ""
	definitions, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = definitions, hash
	state.AIControl.RulesHash = hash
	for n := range state.Nations {
		state.Nations[n].NativeEconomy.RulesHash = hash
		state.Nations[n].NativeEconomy.CityOrder.RulesHash = hash
		state.Nations[n].NativeEconomy.Peace.RulesHash = hash
	}
	for n := range state.Cities {
		state.Cities[n].NativeEconomy.RulesHash = hash
	}
	legacy, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	old, _ := json.Marshal(legacy)
	if legacy.NativeStrategicCityMetrics != nil || bytes.Contains(old, []byte("native_strategic_city_metrics")) {
		t.Fatal("old selected profile gained private metric wire")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ProjectContext(ctx, state, "a"); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestNativeStrategicCityMetricsUnknownViewerKeepsPublicProjectionAvailable(t *testing.T) {
	state := nativeStrategicMetricsViewFixture(t)
	p, err := Project(state, "not-an-actor")
	if err != nil || p.NativeStrategicCityMetrics != nil {
		t.Fatal("public unlisted viewer acquired own metrics or projection failure", err)
	}
}
