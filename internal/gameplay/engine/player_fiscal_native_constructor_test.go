package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeFiscalPolicyFixture(t *testing.T, eligible bool) State {
	t.Helper()
	state := nativeParticipantConstructorFixture(t)
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	for n := range runtime.Governments {
		g := &runtime.Governments[n]
		cap, exact := g.Fiscal.ExactSciencePercent()
		if !exact {
			t.Fatal("fixture cap unknown")
		}
		g.MaxSciencePercent = newNativeConstructorInt(cap)
		if g.ID == "B_TYRANNY" {
			g.PublicWorksBonus = 9
		}
		if !eligible && g.ID != "Z_ANARCHY" {
			g.EnableAdvanceID = "D"
		}
	}
	runtime.PlayerFiscalInitialization = &rules.RuntimePlayerFiscalInitialization{Version: rules.PlayerFiscalInitializationVersion, GovernmentOrder: append([]string(nil), runtime.NativeController.GovernmentOrder...), PublicWorksPercent: 37}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	// Fresh unconstructed fixture: NO actors, original work or callback history.
	// Bind empty constructor control to this newly built test pin, not a live save.
	if len(state.Players) != 0 || len(state.Nations) != 0 || len(state.AIControl.Players) != 0 {
		t.Fatal("fixture is not fresh construction")
	}
	state.AIControl.RulesHash = hash
	if _, err := rules.CompileRuntime(raw, hash); err != nil {
		t.Fatal("invalid native fixture pin", err)
	}
	return state
}
func TestNativePlayerConstructorUsesSelectedFiscalInitializationPolicy(t *testing.T) {
	state := nativeFiscalPolicyFixture(t, true)
	next, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Nations) != 1 || next.Nations[0].PublicWorksPercent == nil || *next.Nations[0].PublicWorksPercent != 37 || next.Nations[0].PublicWorks != 0 || next.Nations[0].Gold != 75 {
		t.Fatal("native path ignored selected new-game fiscal policy", next.Nations)
	}
}
func TestNativePlayerFiscalFallbackCannotRetainOtherGovernmentScienceCap(t *testing.T) {
	state := nativeFiscalPolicyFixture(t, false)
	next, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	p := next.Nations[0]
	if p.GovernmentID != "Z_ANARCHY" || p.SciencePercent == nil || *p.SciencePercent != 20 || maxSciencePercentForNation(p) != 20 {
		t.Fatal("source pre-fallback science cap mismatch retained", p)
	}
	if p.Workday == nil || *p.Workday != 1 || p.Readiness != "war" {
		t.Fatal("fallback changed government1 social defaults or initial readiness", p)
	}
}
