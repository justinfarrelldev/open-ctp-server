package visibility

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeHealthProjectionState(t *testing.T) engine.State {
	t.Helper()
	state := fixtureState()
	state.Nations = []engine.Nation{{ID: "a"}, {ID: "b"}}
	runtime := rules.RuntimeRules{CompatibilityVersion: state.Rules.Version, Starter: rules.RuntimeStarter{TypeID: "U", Domain: engine.DomainLand, Movement: 100, Health: 10}, NativePhysicalOrderVersion: rules.NativePhysicalOrderVersion, NativeUnitHealthVersion: rules.NativeUnitHealthVersion, Production: []rules.RuntimeProduction{{ID: "U", Kind: "unit", Cost: 1}}, Units: []rules.RuntimeUnitDefinition{{ID: "U", SourceIndex: 1, Domain: engine.DomainLand, Health: 10, Movement: 100, NativeHealth: &rules.RuntimeNativeUnitHealth{Version: rules.NativeUnitHealthVersion, UnitID: "U", SourceIndex: 0, SourceSHA256: strings.Repeat("a", 64), Maximum: 10, MaximumReciprocal: 1}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	for n := range state.Units {
		state.Units[n].TypeID = "U"
		state.Units[n].Health = 1
		state.Units[n].MaxHealth = 10
		professional := false
		state.Units[n].IsProfessional = false
		state.Units[n].NativeHealth = &engine.NativeUnitHealth{Version: engine.NativeUnitHealthVersion, Current: .5, Professional: &professional}
	}
	state.Units[1].TileID = "1,0"
	return state
}
func TestNativeUnitHealthOwnerExactCopyAndForeignPrivateNoninterference(t *testing.T) {
	state := nativeHealthProjectionState(t)
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range projection.Units {
		if unit.OwnerID == "a" {
			if unit.NativeHealth == nil || unit.NativeHealth.Current != .5 || unit.Health != 1 {
				t.Fatal("exact own HP missing", unit)
			}
		} else if unit.NativeHealth != nil {
			t.Fatal("foreign exact health leaked", unit)
		}
	}
	state.Units[1].NativeHealth.Current = 7.25
	state.Units[1].Health = 8
	*state.Units[1].NativeHealth.Professional = true
	state.Units[1].IsProfessional = true
	other, err := Project(state, "a")
	if err != nil || !reflect.DeepEqual(projection, other) {
		t.Fatal("foreign exact damage changed observer", err)
	}
	for n := range projection.Units {
		if projection.Units[n].NativeHealth != nil {
			projection.Units[n].NativeHealth.Current = 9
			*projection.Units[n].NativeHealth.Professional = true
		}
	}
	if state.Units[0].NativeHealth.Current != .5 || *state.Units[0].NativeHealth.Professional {
		t.Fatal("owned DTO HP aliases aggregate")
	}
	legacy, err := Project(fixtureState(), "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(legacy)
	if err != nil || strings.Contains(string(raw), "native_health") {
		t.Fatal("legacy DTO acquired native health", err)
	}
}
