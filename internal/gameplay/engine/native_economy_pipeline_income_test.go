package engine

import (
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestNativePipelineDyingCityIncomeRemainsActualOnceInNationReceipt(t *testing.T) {
	state, runtime := nativePipelineState(t)
	state.Nations[0].Gold = 0
	state.Cities[0].Population = 1
	state.Cities[0].Specialists = nil
	state.Cities[0].StarvationTurns = 0
	for n := range runtime.Movement.Terrains {
		if runtime.Movement.Terrains[n].ID == "TERRAIN_PLAINS" {
			runtime.Movement.Terrains[n].Food = 0
		}
	}
	repinNativePipeline(t, &state, runtime)
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-dying-city-income", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	// Actual1 terrainworker:fullcenter20+ceil(1/6*two20cells)=27.
	// Wages4,scienceceil23*.5=12,trade11-trunc11*.10=10.
	// Sourcecredits BEFORE final population disappears.
	receipt := next.Nations[0].NativeEconomy.Income
	if len(next.Cities) != 0 || next.Nations[0].Gold != 10 || receipt == nil || receipt.OwnGold != 10 || len(receipt.CityIDs) != 1 || receipt.CityIDs[0] != "home" || !receipt.Settled {
		t.Fatalf("dead city's real income lost/recredited: cities%v gold%d receipt%+v", next.Cities, next.Nations[0].Gold, receipt)
	}
	raw, err := CanonicalStateJSON(next)
	if err != nil {
		t.Fatal(err)
	}
	next, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := CanonicalStateJSON(next)
	if err := advanceNativeTreasury(&next, runtime); err == nil {
		t.Fatal("settled actual receipt reused")
	}
	after, _ := CanonicalStateJSON(next)
	if string(before) != string(after) {
		t.Fatal("repeated settlement changed canonical state")
	}
}

// CollectOtherTrade5912 -> Gold::AddIncome234 changes the wallet IMMEDIATELY;
// later actual cities may pay their wage gap with earlier actual income.
func TestNativePipelineZThenAImmediateIncomeFundsLaterWagesNoTreasuryDuplicate(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		state, _ := nativeOrderedIncomeState(t)
		state.Players[0].Controller = controller
		raw, _ := CanonicalStateJSON(state)
		state, err := DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-income-order", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		// Z40-8wages=32; science16; crime trunc1.6=1 =>15 actualincome.
		// A's full single cell20-24wages=>one4 walletdebit, trade0.
		// Actualwallet11, not delayed15 or duplicated26.
		if next.Nations[0].Gold != 11 {
			t.Fatalf("%s delayed/doubled actualcityincome: gold%d want11", controller, next.Nations[0].Gold)
		}
		raw, err = CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		restored, err := DecodeCanonicalStateJSON(raw)
		if err != nil || restored.Nations[0].Gold != 11 {
			t.Fatalf("income restart: %v %v", restored.Nations[0].Gold, err)
		}
		replay, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-income-order", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
		if err != nil {
			t.Fatal(err)
		}
		replayed, _ := CanonicalStateJSON(replay)
		if string(raw) != string(replayed) {
			t.Fatal("ordinary original-input replay changed income/receipt/year state")
		}
	}
}

func nativeOrderedIncomeState(t *testing.T) (State, *rules.RuntimeRules) {
	t.Helper()
	state, runtime := nativePipelineState(t)
	state.Nations[0].Gold = 0
	state.Cities[0].ID = "Z"
	state.Cities[0].NativeEconomy.CityID = "Z"
	state.Cities[0].NativeEconomy.Ecology.CityID = "Z"
	state.Cities[0].NativeEconomy.Capital.CityID = "Z"
	for n := range state.Tiles {
		if state.Tiles[n].InfluenceCityID == "home" {
			state.Tiles[n].InfluenceCityID = "Z"
		}
	}
	state.Nations[0].NativeEconomy.CityOrder.IDs = []string{"Z"}
	a := state.Cities[0]
	a.ID = "A"
	a.TileID = "other"
	a.Population = 7
	a.NativeEconomy = nil
	state.Cities = append(state.Cities, a)
	state.Tiles = append(state.Tiles, Tile{ID: "other", X: 10, Terrain: "TERRAIN_PLAINS", OwnerID: "player-a", InfluenceCityID: "A"})
	if err := initializeNativeCityEconomy(&state, "A", runtime); err != nil {
		t.Fatal(err)
	}
	return state, runtime
}

func TestNativePipelineEarlierActualIncomeAvoidsLaterAutomaticSale(t *testing.T) {
	state, runtime := nativeOrderedIncomeState(t)
	runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_INCOME_MAINTENANCE", Cost: 40, Upkeep: 10, ObsoleteBy: []string{}, RawFields: json.RawMessage(`[]`)})
	runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_INCOME_MAINTENANCE", Kind: ProductionBuilding, Cost: 40, Upkeep: 10})
	repinNativePipeline(t, &state, runtime)
	state.Cities[1].Buildings = []Building{{ID: "B_INCOME_MAINTENANCE"}}
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-income-prevents-sale", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := cityByID(next, "A")
	// EarlierZcredited15; laterA's wagegap4 leaves11, upkeep10 leaves1.
	// Delayedincome wouldforceA's halfcost20 sale and forfeit its surplus.
	if next.Nations[0].Gold != 1 || len(a.Buildings) != 1 || a.Buildings[0].ID != "B_INCOME_MAINTENANCE" {
		t.Fatalf("earlieractualincome unavailable to maintenance: gold%d buildings%+v", next.Nations[0].Gold, a.Buildings)
	}
}

func TestNativePipelineImmediateConversionFundsRecipientLaterActualCity(t *testing.T) {
	state, runtime := nativeOrderedIncomeState(t)
	zero, science := 0, 50
	state.Nations[1].GovernmentID = "GOV_NATIVE_TEST"
	state.Nations[1].Gold = 0
	state.Nations[1].Workday = &zero
	state.Nations[1].Wages = &zero
	state.Nations[1].Rations = &zero
	state.Nations[1].SciencePercent = &science
	a, _ := cityByID(state, "A")
	oldOwner := a.OwnerID
	a.OwnerID = "player-b"
	transferNativeCityEconomy(&state, a, runtime, false, oldOwner)
	for n := range state.Tiles {
		if state.Tiles[n].ID == "other" {
			state.Tiles[n].OwnerID = "player-b"
		}
	}
	z, _ := cityByID(state, "Z")
	z.ConvertedToPlayerID = "player-b"
	z.ConvertedBy = "cleric"
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-immediate-conversion", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	// Zpostscience16=>conversiontrunc(16*.2)=3, own13-crime1=12.
	// Recipientgets3 BEFORE A's4wagegap; wallet0, notdelayedfuture3.
	if next.Nations[0].Gold != 12 || next.Nations[1].Gold != 0 {
		t.Fatalf("conversion delayed/doubled: own%d recipient%d", next.Nations[0].Gold, next.Nations[1].Gold)
	}
}
