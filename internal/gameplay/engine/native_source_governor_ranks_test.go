package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestNativeGovernorRanksUseOnlyOwnedMetricExtrema(t *testing.T) {
	samples := []nativeGovernorRankSample{
		{id: "forge", production: 18, growth: -2, commerce: 6, happiness: 71, threat: 10, power: 4},
		{id: "market", production: 2, growth: 3, commerce: 22, happiness: 71, threat: 30, power: 20},
		{id: "town", production: 10, growth: 1, commerce: 14, happiness: 71, threat: 20, power: 10},
	}
	ranks := nativeOwnedGovernorRanks(samples, 20)
	if got := ranks["forge"]; got != (retail.CityRanks{Production: 1, Happiness: 1, Power: .2}) {
		t.Fatalf("forge ranks = %+v", got)
	}
	if got := ranks["market"]; got != (retail.CityRanks{Growth: 1, Commerce: 1, Happiness: 1, Threat: 1, Power: 1}) {
		t.Fatalf("market ranks = %+v", got)
	}
	if got := ranks["town"]; got != (retail.CityRanks{Production: .5, Growth: .6, Commerce: .5, Happiness: 1, Threat: .5, Power: .5}) {
		t.Fatalf("town ranks = %+v", got)
	}
}
