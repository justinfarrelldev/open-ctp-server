package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeEconomyState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		root = filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game")
	}
	directory := filepath.Join(root, "ctp2_data", "default", "gamedata")
	db, err := rules.LoadRetailRulesFromDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(db)
	runtime.PollutionDisabled = true
	for i := range runtime.StartingAdvances.Difficulties {
		runtime.StartingAdvances.Difficulties[i].Effects.ControllerPolicy = rules.ControllerNeutralDifficultyV1
	}
	profile, err := rules.ImportNativeEconomy(directory, runtime)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeEconomy = profile
	gov := rules.NativeEconomyGovernment{ID: "GOV_NATIVE_TEST", Values: map[string]float64{}}
	for _, field := range rules.NativeEconomyGovernmentFields() {
		gov.Values[field] = 0
	}
	for _, field := range []string{"FoodCoef", "ProductionCoef", "GoldCoef", "KnowledgeCoef", "CrimeCoef"} {
		gov.Values[field] = 1
	}
	gov.Values["CrimeOffset"] = 85
	gov.Values["TooManyCitiesThreshold"] = 100
	gov.Values["NegativeWorkdayCoef"] = .25
	runtime.Governments = append(runtime.Governments, rules.RuntimeGovernmentDefinition{ID: gov.ID})
	profile.Governments = append(profile.Governments, gov)
	for i := range runtime.Movement.Terrains {
		if runtime.Movement.Terrains[i].ID == "TERRAIN_PLAINS" {
			runtime.Movement.Terrains[i].Food = 30
			runtime.Movement.Terrains[i].Production = 6
			runtime.Movement.Terrains[i].Gold = 20
			runtime.Movement.Terrains[i].CityFood = 0
			runtime.Movement.Terrains[i].CityProduction = 0
			runtime.Movement.Terrains[i].CityGold = 0
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state := task10State()
	state.Rules = RulesPin{Version: runtime.CompatibilityVersion, ContentHash: hash, Definitions: raw}
	state.Units = nil
	zero, science := 0, 50
	state.Nations = []Nation{{ID: "nation-a", GovernmentID: gov.ID, Gold: 100, SciencePercent: &science, Workday: &zero, Wages: &zero, Rations: &zero, Advances: []string{"ADVANCE_DRAMA", "ADVANCE_AGRICULTURE", "ADVANCE_INDUSTRIAL_REVOLUTION", "ADVANCE_ECONOMICS", "ADVANCE_CLASSICAL_EDUCATION"}}, {ID: "nation-b", Gold: 100}}
	state.Tiles = []Tile{{ID: "a", Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}, {ID: "b", X: 1, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}, {ID: "c", Y: 1, Terrain: "TERRAIN_PLAINS", InfluenceCityID: "home", OwnerID: "player-a"}}
	state.Cities = []City{{ID: "home", OwnerID: "player-a", FounderID: "player-a", TileID: "a", Population: 3, Specialists: map[string]int{"POP_SLAVE": 1}, StoredFood: 17}}
	if err := initializeNativeCityEconomy(&state, "home", &runtime); err != nil {
		t.Fatal(err)
	}
	return state, &runtime
}

func TestNativeEconomyLiteralSourcePipelinesAndFractionalHappiness(t *testing.T) {
	state, _ := nativeEconomyState(t)
	// Source CollectResources: full center + ceil(3/6 * two partial cells).
	// Food60, production12, gross trade40. Slaves work but eat/pay no wages.
	quote, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := quote.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil || result == nil {
		t.Fatal(err)
	}
	if result.ProducedFood != 60 || result.FoodConsumed != 24 || result.FoodDelta != 36 || result.GrossProduction != 12 || result.NetProduction != 12 || result.GrossGold != 40 || result.Wages != 8 || result.Science != 16 || result.NetGold != 16 || result.GrowthRate != 900 || result.Happiness != 75 || result.Value != 28 {
		t.Fatalf("literal source base pipeline: %+v", result)
	}
	// Income: source DoSupport40-8=32 -> ceil(32*.5)=16 science ->trade16.
	// Value12 shields+16 trade (no stored-food/shield or pretax substitution).
	before, _ := CanonicalStateJSON(state)
	for n := 0; n < 3; n++ {
		again, err := quote.City(context.Background(), "home", "player-a", nil, nil)
		if err != nil || again.ProducedFood != 60 {
			t.Fatal("mutable compounded source probe", err)
		}
	}
	after, _ := CanonicalStateJSON(state)
	if !bytes.Equal(before, after) {
		t.Fatal("native forecast changed cache/food/RNG")
	}
}

func TestNativeEconomySourceEffectChronologyActualCashScienceAndValue(t *testing.T) {
	state, runtime := nativeEconomyState(t)
	field := func(key, value string) rules.RetailRawField {
		return rules.RetailRawField{Key: key, Values: []string{value}}
	}
	bfields, _ := json.Marshal([]rules.RetailRawField{field("FoodPercent", "0.1"), field("ProductionPercent", "0.25"), field("CommercePercent", "0.25"), field("SciencePercent", "0.1"), field("HappyInc", "1"), field("LowerCrime", "-0.1")})
	wfields, _ := json.Marshal([]rules.RetailRawField{field("IncreaseFoodAllCities", "20"), field("IncreaseProduction", "10"), field("IncHappinessEmpire", "2")})
	runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_NATIVE_TEST", Kind: ProductionBuilding, Cost: 100, Upkeep: 5}, rules.RuntimeProduction{ID: "W_NATIVE_TEST", Kind: ProductionWonder, Cost: 200})
	runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_NATIVE_TEST", Cost: 100, Upkeep: 5, ObsoleteBy: []string{}, RawFields: bfields})
	runtime.NativeEconomy.Wonders = append(runtime.NativeEconomy.Wonders, rules.NativeEconomyAsset{ID: "W_NATIVE_TEST", Cost: 200, ObsoleteBy: []string{}, RawFields: wfields})
	for i := range runtime.NativeEconomy.Governments {
		if runtime.NativeEconomy.Governments[i].ID == "GOV_NATIVE_TEST" {
			g := runtime.NativeEconomy.Governments[i].Values
			g["FoodCoef"] = 1.25
			g["ProductionCoef"] = 1.15
			g["GoldCoef"] = 1.25
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.Cities[0].NativeEconomy.RulesHash = hash
	minus := -1
	state.Nations[0].Workday = &minus
	state.Cities[0].NativeEconomy.Crime = .1
	state.Cities[0].Buildings = []Building{{ID: "B_NATIVE_TEST", Upkeep: 5}}
	state.Cities[0].ConvertedToPlayerID = "player-b"
	state.Cities[0].ConvertedBy = "cleric"
	state.Wonders = []Wonder{{ID: "W_NATIVE_TEST", OwnerID: "player-a", CityID: "home"}}
	state.TradeRoutes = []TradeRoute{{ID: "route", SourceCityID: "home", DestinationCityID: "home", Gold: 7}}
	inspector, err := NewNativeEconomicInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Food60 ->66 ->80 ->100 ->crime10 =>90. Production12 ->14
	// ->18 ->20 ->23 ->crime3 ->franchise absent =>20. Gold40-8-5
	// =>27, science14+ceil1.4=16-crime2=14; trade13+trunc3.25=16
	// +route7=23 ->trunc28.75=28 ->conversion5 ->crime2 =>21.
	if result.ProducedFood != 90 || result.GrossProduction != 23 || result.NetProduction != 20 || result.Science != 14 || result.NetGold != 21 || result.ConvertedGold != 5 || result.Happiness != 77.75 || result.NextCrime != .06525 || result.Value != 348 || result.GrowthRate != 1650 {
		t.Fatalf("literal source effect order: %+v", result)
	}
	state.Cities[0].NativeEconomy = result.State()
	state.Cities[0].Yields = result.Yield()
	advanceTreasury(&state, runtime)
	if state.Nations[0].Gold != 121 || state.Nations[1].Gold != 105 {
		t.Fatalf("ordinary native income/conversion debited twice or lost: %+v", state.Nations)
	}
	if got := researchRate(state, state.Nations[0]); got != 14 {
		t.Fatalf("ordinary native science resplit/double-counted: %d", got)
	}
}
