package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// AI-068: source paid wage gap must not be charged again by building support.
func TestNativePipelineActualFundingOneGapAndConservativeSaleOvershoot(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, runtime := nativePipelineState(t)
			state.Players[0].Controller = controller
			state.Nations[0].Gold = 100
			plan, err := applyNativePipelineSupport(&state, &state.Cities[0], runtime, 5, 8, 0)
			if err != nil || state.Nations[0].Gold != 97 || plan.Trade != 0 {
				t.Fatalf("one paid3 gap, notsource double6: %+v gold%d %v", plan, state.Nations[0].Gold, err)
			}
			state.Nations[0].Gold = 1
			fields, _ := json.Marshal([]rules.RetailRawField{})
			runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_SELL", Kind: ProductionBuilding, Cost: 20, Upkeep: 11})
			runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_SELL", Cost: 20, Upkeep: 11, ObsoleteBy: []string{}, RawFields: fields})
			state.Cities[0].Buildings = []Building{{ID: "B_SELL", Upkeep: 11}}
			plan, err = applyNativePipelineSupport(&state, &state.Cities[0], runtime, 5, 0, 11)
			if err != nil || state.Nations[0].Gold != 1 || plan.Trade != 0 || len(state.Cities[0].Buildings) != 0 {
				t.Fatalf("sell10 offsets6; source surplus4 forfeited WITHOUT unrelated treasurywipe: %+v gold%d %v", plan, state.Nations[0].Gold, err)
			}
		})
	}
}

func TestNativePipelineReadonlyUnfundedTradeRemainsSignedWithoutSalesOrDebit(t *testing.T) {
	state, runtime := nativePipelineState(t)
	for n := range runtime.Movement.Terrains {
		if runtime.Movement.Terrains[n].ID == "TERRAIN_PLAINS" {
			runtime.Movement.Terrains[n].Gold = 2
		}
	}
	repinNativePipeline(t, &state, runtime)
	before, _ := CanonicalStateJSON(state)
	inspector, _ := NewNativeEconomicInspector(state)
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	// Collected4, wages8 =>unpaid projected-4; no science/commerce on negative.
	if err != nil || result == nil || result.NetGold != -4 {
		t.Fatalf("readonly deficit clamped/treatedasactualpaid: %+v %v", result, err)
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("readonly funding changed canonical wallet/buildings/history")
	}
}

func TestNativePipelineActualYearUnfundedWagesSharedCashScienceRestart(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, runtime := nativePipelineState(t)
			state.Players[0].Controller = controller
			for n := range runtime.Movement.Terrains {
				if runtime.Movement.Terrains[n].ID == "TERRAIN_PLAINS" {
					runtime.Movement.Terrains[n].Gold = 2
				}
			}
			repinNativePipeline(t, &state, runtime)
			next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-native-shortfall", ActorPlayerID: "player-a", Type: CommandRoundComplete, Payload: []byte(`{}`)}, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			// Actual collected4 wages8: one4 debit before treasury, no science, and no
			// duplicate player-wrapper debit. Starting100 ends96 for either controller.
			if next.Nations[0].Gold != 96 || next.Cities[0].NativeEconomy.Science != 0 || next.Cities[0].NativeEconomy.NetGold != 0 {
				t.Fatalf("actual funding year duplicated income/cost/science: %+v %+v", next.Nations[0], next.Cities[0].NativeEconomy)
			}
			raw, err := CanonicalStateJSON(next)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			if restored.Nations[0].Gold != 96 {
				t.Fatal("restart duplicated shortfall debit")
			}
		})
	}
}
