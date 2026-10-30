package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativePipelineOrdinaryManualBuildingSaleBothControllersOnceRestart(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state, runtime := nativePipelineState(t)
			state.Players[0].Controller = controller
			fields, _ := json.Marshal([]rules.RetailRawField{})
			runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_MANUAL", Kind: ProductionBuilding, Cost: 20, Upkeep: 2})
			runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_MANUAL", Cost: 20, Upkeep: 2, ObsoleteBy: []string{}, RawFields: fields})
			repinNativePipeline(t, &state, runtime)
			state.Cities[0].Buildings = []Building{{ID: "B_MANUAL", Upkeep: 2}}
			inspector, _ := NewInspector(state)
			quote, err := inspector.OwnNativeBuildingSales(context.Background(), "player-a", "home")
			if err != nil || quote == nil || len(quote.Options) != 1 || quote.Options[0].Gold != 10 {
				t.Fatalf("actual source sale quote: %+v %v", quote, err)
			}
			payload, _ := json.Marshal(SellBuildingPayload{CityID: "home", BuildingID: "B_MANUAL"})
			next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "sale", ActorPlayerID: "player-a", Type: CommandSellBuilding, Payload: payload}, state.Rules, fixtureSources())
			if err != nil {
				t.Fatal(err)
			}
			if next.Nations[0].Gold != 110 || len(next.Cities[0].Buildings) != 0 {
				t.Fatal("manual sale not one source half-cost TREASURY credit")
			}
			raw, _ := CanonicalStateJSON(next)
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			restored.Cities[0].Buildings = []Building{{ID: "B_MANUAL", Upkeep: 2}}
			if _, _, _, err := Apply(restored, Command{SchemaVersion: CommandSchemaV1, ID: "sale-again", ActorPlayerID: "player-a", Type: CommandSellBuilding, Payload: payload}, restored.Rules, fixtureSources()); err == nil {
				t.Fatal("same-turn sale guard lost across restart")
			}
		})
	}
}
