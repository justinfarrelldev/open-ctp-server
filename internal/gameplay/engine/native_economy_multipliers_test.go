package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeEconomyBrokerageCathedralSourceMultipliers(t *testing.T) {
	state, runtime := nativeEconomyState(t)
	b, _ := json.Marshal([]rules.RetailRawField{{Key: "CommercePercent", Values: []string{"0.5"}}, {Key: "HappyInc", Values: []string{"3"}}, {Key: "Brokerage"}, {Key: "Cathedral"}})
	w, _ := json.Marshal([]rules.RetailRawField{{Key: "IncreaseBrokerages", Values: []string{"50"}}, {Key: "IncreaseCathedrals", Values: []string{"50"}}})
	runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_NATIVE_MULT", Kind: ProductionBuilding, Cost: 100}, rules.RuntimeProduction{ID: "W_NATIVE_MULT", Kind: ProductionWonder, Cost: 200})
	runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_NATIVE_MULT", Cost: 100, ObsoleteBy: []string{}, RawFields: b})
	runtime.NativeEconomy.Wonders = append(runtime.NativeEconomy.Wonders, rules.NativeEconomyAsset{ID: "W_NATIVE_MULT", Cost: 200, ObsoleteBy: []string{}, RawFields: w})
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Cities[0].NativeEconomy.RulesHash = hash
	state.Cities[0].Buildings = []Building{{ID: "B_NATIVE_MULT"}}
	state.Wonders = []Wonder{{ID: "W_NATIVE_MULT", OwnerID: "player-a", CityID: "home"}}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	// buildingutil commerce .5+.5*.50=.75: source trade16+trunc12=28.
	// Cathedral HappyInc3+trunc(3*.50)=4, not rounded5; happiness79.
	if err != nil || result == nil || !result.HappinessKnown || result.Happiness != 79 || result.NetGold != 28 || result.Value != 340 {
		t.Fatalf("literal source multipliers: %+v %v", result, err)
	}
}
