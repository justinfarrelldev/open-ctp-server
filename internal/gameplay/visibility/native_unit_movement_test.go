package visibility

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeUnitMovementOwnerCopyAndForeignNoninterference(t *testing.T) {
	state := nativeHealthProjectionState(t)
	rt, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
	rt.Units[0].Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand}
	rt.Units[0].NativeMovement = &rules.RuntimeNativeUnitMovement{Version: rules.NativeUnitMovementVersion, UnitID: "U", SourceSHA256: strings.Repeat("a", 64), Maximum: 100, MaximumDeclared: true}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	for n := range state.Units {
		state.Units[n].NativeMovement = &engine.NativeUnitMovement{Version: engine.NativeUnitMovementVersion, Current: 2.25}
		state.Units[n].Movement = 2
		state.Units[n].MaxMovement = 100
	}
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range projection.Units {
		if unit.OwnerID == "a" {
			if unit.NativeMovement == nil || unit.NativeMovement.Current != 2.25 {
				t.Fatal("own exact MP missing", unit)
			}
		} else if unit.NativeMovement != nil {
			t.Fatal("foreign raw MP leaked", unit)
		}
	}
	if err := engine.SetNativeUnitMovement(&state.Units[1], .5); err != nil {
		t.Fatal(err)
	}
	other, err := Project(state, "a")
	if err != nil || !reflect.DeepEqual(projection, other) {
		t.Fatal("hidden foreign MP affected observer", err)
	}
	for n := range projection.Units {
		if projection.Units[n].NativeMovement != nil {
			projection.Units[n].NativeMovement.Current = 9
		}
	}
	if state.Units[0].NativeMovement.Current != 2.25 {
		t.Fatal("owner DTO aliases canonical MP")
	}
	legacy, err := Project(fixtureState(), "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(legacy)
	if err != nil || strings.Contains(string(raw), "native_movement") {
		t.Fatal("legacy projection gained guessed movement", err)
	}
}
