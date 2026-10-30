package engine

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeBuildingSaleIsImmediateSharedCityManagement(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			t.Run(mode+"/"+controller, func(t *testing.T) {
				state, runtime := nativePipelineState(t)
				runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
				fields, _ := json.Marshal([]rules.RetailRawField{})
				runtime.Production = append(runtime.Production, rules.RuntimeProduction{ID: "B_MANUAL", Kind: ProductionBuilding, Cost: 20, Upkeep: 2})
				runtime.NativeEconomy.Buildings = append(runtime.NativeEconomy.Buildings, rules.NativeEconomyAsset{ID: "B_MANUAL", Cost: 20, Upkeep: 2, ObsoleteBy: []string{}, RawFields: fields})
				repinNativePipeline(t, &state, runtime)
				state.Phase.Mode = mode
				state.Players[0].Controller = controller
				state.Cities[0].Buildings = []Building{{ID: "B_MANUAL", Upkeep: 2}}
				raw, err := CanonicalStateJSON(state)
				if err != nil {
					t.Fatal(err)
				}
				state, err = DecodeCanonicalStateJSON(raw)
				if err != nil {
					t.Fatal(err)
				}
				phase, policy, rng := state.Phase, state.Policy, state.RetailRNG
				next, events, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "native-management-sale", ActorPlayerID: "player-a", Type: CommandSellBuilding, Payload: []byte(`{"city_id":"home","building_id":"B_MANUAL"}`)}, state.Rules, fixtureSources())
				if err != nil {
					t.Fatal(err)
				}
				if len(events) != 1 || events[0].Type != "building.sold" || next.Nations[0].Gold != 110 || len(next.Cities[0].Buildings) != 0 {
					t.Fatal("sale deferred instead of actual source city management", events, next.Nations[0].Gold)
				}
				if !reflect.DeepEqual(next.Phase, phase) || !reflect.DeepEqual(next.Policy, policy) || !reflect.DeepEqual(next.RetailRNG, rng) {
					t.Fatal("sale changed phase/queue/RNG")
				}
			})
		}
	}
}
