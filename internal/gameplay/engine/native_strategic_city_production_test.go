package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Genuine infection constructor + actual source city-year prepass, not a
// synthetic ProductionKnown flag or a forecast relabelled as current cache.
func TestNativeStrategicCityProductionBecomesKnownOnlyFromActualSourcePrepass(t *testing.T) {
	state, runtime := nativePhysicalWorldState(t, func(_ *State, rt *rules.RuntimeRules) {
		rt.NativeStrategicCityMetricsVersion = rules.NativeStrategicCityMetricsVersion
		rt.NativeEconomy.Infection = &rules.NativeEconomicInfection{Version: rules.NativeEconomicInfectionVersion, BioTurns: 5, NanoTurns: 5, BioUnhappiness: -5, BioSpreadChance: .3, NanoSpreadChance: .2, NanoBuildingKillPercentage: .3, PlagueKillPercentage: .2}
	})
	state.Cities = []City{{ID: "home", TypeID: "UNIT_CITY", OwnerID: "player-a", FounderID: "player-a", TileID: "a", Population: 3, Specialists: map[string]int{"POP_SLAVE": 1}}}
	for n := range state.Tiles {
		if state.Tiles[n].ID != "unowned-fourth" {
			state.Tiles[n].OwnerID = "player-a"
			state.Tiles[n].InfluenceCityID = "home"
		}
	}
	if err := initializeNativeCityEconomy(&state, "home", runtime); err != nil {
		t.Fatal(err)
	}
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	before, err := inspector.OwnNativeStrategicCityMetrics(context.Background(), "player-a")
	if err != nil || before == nil || len(before.Cities) != 1 || before.Cities[0].Metrics.GrossProduction != nil || before.Cities[0].Metrics.Value != nil {
		t.Fatal("birth/query certified unprocessed production", before, err)
	}
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	after, err := inspector.OwnNativeStrategicCityMetrics(context.Background(), "player-a")
	if err != nil || after.Cities[0].Metrics.GrossProduction == nil || *after.Cities[0].Metrics.GrossProduction != 12 || after.Cities[0].Metrics.Value == nil {
		t.Fatal("actual source production remained permanently unknown", after, err)
	}
	same, err := inspector.OwnNativeCityMetrics(context.Background(), "home", "player-a")
	if err != nil || same.Value == nil || *after.Cities[0].Metrics.Value != *same.Value {
		t.Fatal("strategic value duplicated/diverged from shared current source getter", same, err)
	}
	originalTurn := *after.Cities[0].CacheTurn
	state.Phase.Turn += 2
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	retained, err := inspector.OwnNativeStrategicCityMetrics(context.Background(), "player-a")
	if err != nil || retained.Cities[0].CacheTurn == nil || *retained.Cities[0].CacheTurn != originalTurn || *retained.Cities[0].Metrics.GrossProduction != 12 {
		t.Fatal("retained cache was retimed or forecast recomputed", retained, err)
	}
	state.Cities[0].NativeEconomy.ProductionKnown = false
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := inspector.OwnNativeStrategicCityMetrics(context.Background(), "player-a")
	if err != nil || unknown.Cities[0].Metrics.GrossProduction != nil || unknown.Cities[0].Metrics.Value != nil || unknown.Cities[0].Metrics.GrossGold == nil {
		t.Fatal("legacy numeric values substituted for actual source production knownness", unknown, err)
	}
}
