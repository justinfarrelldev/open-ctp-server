package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeEconomyFoodRetainsSourceDoubleBeforeWonderAndGovernmentCeil(t *testing.T) {
	state, runtime := nativeEconomyState(t)
	for n := range runtime.Movement.Terrains {
		switch runtime.Movement.Terrains[n].ID {
		case "TERRAIN_PLAINS":
			runtime.Movement.Terrains[n].Food = 3
		case "TERRAIN_FOREST":
			runtime.Movement.Terrains[n].Food = 1
		}
	}
	state.Tiles[2].Terrain = "TERRAIN_FOREST"
	b, _ := json.Marshal([]rules.RetailRawField{{Key: "FoodPercent", Values: []string{"0.1"}}})
	w, _ := json.Marshal([]rules.RetailRawField{{Key: "IncreaseFoodAllCities", Values: []string{"20"}}})
	runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_NATIVE_FOOD", Kind: ProductionBuilding, Cost: 1}, rules.RuntimeProduction{ID: "W_NATIVE_FOOD", Kind: ProductionWonder, Cost: 1})
	runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_NATIVE_FOOD", Cost: 1, ObsoleteBy: []string{}, RawFields: b})
	runtime.NativeEconomy.Wonders = append(runtime.NativeEconomy.Wonders, rules.NativeEconomyAsset{ID: "W_NATIVE_FOOD", Cost: 1, ObsoleteBy: []string{}, RawFields: w})
	for n := range runtime.NativeEconomy.Governments {
		if runtime.NativeEconomy.Governments[n].ID == "GOV_NATIVE_TEST" {
			runtime.NativeEconomy.Governments[n].Values["FoodCoef"] = 1.25
		}
	}
	raw, hash, _ := rules.CanonicalRuntimeDefinitions(*runtime)
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Cities[0].NativeEconomy.RulesHash = hash
	state.Cities[0].Buildings = []Building{{ID: "B_NATIVE_FOOD"}}
	state.Wonders = []Wonder{{ID: "W_NATIVE_FOOD", OwnerID: "player-a", CityID: "home"}}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	// citydata.h gross/produced food are DOUBLE: collected5 ->5.5, wonder
	// ceil(5.5*.20)=2 ->7.5, government ceil(7.5*1.25)=10. Early int gives8.
	if err != nil || result == nil || result.ProducedFood != 10 {
		t.Fatalf("source fractional food chronology: %+v %v", result, err)
	}
}
