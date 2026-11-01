package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
	"strings"
	"testing"
)

func TestNativeUnitResetFlagsAreOwnerOnlyAndOwned(t *testing.T) {
	state := nativeHealthProjectionState(t)
	rt, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	rt.NativeUnitMovementVersion = rules.NativeUnitMovementVersion
	rt.NativeUnitResetVersion = rules.NativeUnitResetVersion
	rt.Units[0].Mobility = &rules.RuntimeUnitMobility{Version: rules.OriginalUnitMobilityVersion, Movement: rules.NativeMoveLand}
	rt.Units[0].NativeMovement = &rules.RuntimeNativeUnitMovement{Version: rules.NativeUnitMovementVersion, UnitID: "U", SourceSHA256: strings.Repeat("a", 64), Maximum: 100, MaximumDeclared: true}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = raw, hash
	for n := range state.Units {
		first := true
		state.Units[n].FirstMove = &first
		state.Units[n].Movement, state.Units[n].MaxMovement = 2, 100
		state.Units[n].NativeMovement = &engine.NativeUnitMovement{Version: engine.NativeUnitMovementVersion, Current: 2.25, ResetFlags: &engine.NativeUnitResetFlags{Version: rules.NativeUnitResetVersion, Entrenching: true}}
	}
	projection, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range projection.Units {
		if unit.OwnerID != "a" && unit.NativeMovement != nil {
			t.Fatal("foreign reset flags leaked")
		}
	}
	state.Units[1].NativeMovement.ResetFlags.Entrenching = false
	state.Units[1].NativeMovement.ResetFlags.PerformedSpaceTransition = true
	other, err := Project(state, "a")
	if err != nil || !reflect.DeepEqual(projection, other) {
		t.Fatal("foreign reset flags influenced observer", err)
	}
	found := false
	for _, unit := range projection.Units {
		if unit.OwnerID == "a" {
			found = true
			unit.NativeMovement.ResetFlags.Entrenching = false
		}
	}
	if !found || !state.Units[0].NativeMovement.ResetFlags.Entrenching {
		t.Fatal("owner reset flags alias canonical state")
	}
}
