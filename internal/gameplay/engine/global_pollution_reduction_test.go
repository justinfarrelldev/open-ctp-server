package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestGlobalPollutionReductionUsesSourceGlobalWonderObsolescence(t *testing.T) {
	state := State{Players: []Player{{ID: "a", NationID: "na"}, {ID: "b", NationID: "nb"}}, Nations: []Nation{{ID: "na"}, {ID: "nb", Advances: []string{"obsolete"}}}, Wonders: []Wonder{{ID: "reducer", OwnerID: "a"}}}
	runtime := &rules.RuntimeRules{NativeEconomy: &rules.RuntimeNativeEconomy{Version: rules.NativeEconomyVersionV2, Wonders: []rules.NativeEconomyAsset{{ID: "reducer", ObsoleteBy: []string{"obsolete"}, RawFields: []byte(`[{"key":"ReduceWorldPollution","values":["10"]}]`)}}}}
	amount, err := nativeWorldPollutionReduction(state, runtime)
	if err != nil || amount != 0 {
		t.Fatal("obsolete wonder still reduced authoritative global pollution", amount, err)
	}
	state.Nations[1].Advances = nil
	amount, err = nativeWorldPollutionReduction(state, runtime)
	if err != nil || amount != 10 {
		t.Fatal("active owner reduction disappeared", amount, err)
	}
}
