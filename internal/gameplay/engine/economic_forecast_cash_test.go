package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Server compatibility regression, NOT native parity. Actual legacy shared
// advanceTreasury splits already wage-reduced city gold. Nil science is100,
// not zero. Pretax gross/wage probes cannot certify projected treasury.
func TestEconomicForecastSharedCashUnavailableAcrossActualScienceTax(t *testing.T) {
	zero, fifty, hundred := 0, 50, 100
	for _, tc := range []struct {
		name    string
		science *int
		want    int
	}{{"default100", nil, 100}, {"zero", &zero, 148}, {"half", &fifty, 124}, {"all", &hundred, 100}} {
		t.Run(tc.name, func(t *testing.T) {
			state := economicForecastState(t)
			var runtime rules.RuntimeRules
			if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
				t.Fatal(err)
			}
			for i := range runtime.Movement.Terrains {
				if runtime.Movement.Terrains[i].ID == "grassland" {
					runtime.Movement.Terrains[i].Gold = 20
				}
			}
			raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
			if err != nil {
				t.Fatal(err)
			}
			state.Rules.Definitions = raw
			state.Rules.ContentHash = hash
			state.Nations[0].SciencePercent = tc.science
			inspector, err := NewInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			quote, err := inspector.OwnEconomicForecast(context.Background(), OwnEconomicForecastRequest{Version: SharedEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: hash})
			if err != nil || quote == nil || len(quote.Cities) != 1 {
				t.Fatal("independent specialist metrics unavailable", err)
			}
			if quote.CashAvailable {
				t.Fatal("pretax shared probe falsely certified spendable cash")
			}
			if quote.Cities[0].GrossGold != 60 || quote.Cities[0].WagesNeeded != 12 || quote.Cities[0].GrossProduction != 9 {
				t.Fatalf("actual independent shared metrics lost: %+v", quote.Cities[0])
			}
			state.Cities[0].Yields, err = cityYieldWithRuntime(state, state.Cities[0], inspector.runtime)
			if err != nil {
				t.Fatal(err)
			}
			if state.Cities[0].Yields.Gold != 48 {
				t.Fatalf("literal ordinary wage-reduced gold: %+v", state.Cities[0].Yields)
			}
			advanceTreasury(&state, inspector.runtime)
			if state.Nations[0].Gold != tc.want {
				t.Fatalf("actual ordinary treasury%d want%d", state.Nations[0].Gold, tc.want)
			}
		})
	}
}
