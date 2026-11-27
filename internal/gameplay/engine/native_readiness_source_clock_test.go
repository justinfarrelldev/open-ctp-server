package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
	"testing"
)

func nativeReadinessSourceEventState(t *testing.T, configure ...func(*rules.RuntimeRules)) State {
	t.Helper()
	state := nativeParticipantLifecycleFixture(t)
	rt := mustNativeBirthRuntime(t, state)
	rt.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	rt.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	rt.NativeSourceEventsVersion = rules.NativeSourceEventsVersion
	p := &rules.RuntimeNativeReadiness{Version: rules.NativeReadinessVersion, GovernmentSourceHash: strings.Repeat("a", 64), Governments: []rules.NativeReadinessGovernment{}}
	for n, g := range rt.Governments {
		p.Governments = append(p.Governments, rules.NativeReadinessGovernment{ID: g.ID, SourceIndex: n, PeaceHP: .5, AlertHP: .8, WarHP: 1, TurnsToNewReadiness: 20, PeaceHPDeclared: true, AlertHPDeclared: true, WarHPDeclared: true, TurnsDeclared: true})
	}
	rt.NativeReadiness = p
	for _, apply := range configure {
		apply(rt)
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*rt)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	state.AIControl.CatalogHash = rt.NativeController.CatalogHash
	state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rt.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeDiplomaticGenesis(&state, program); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativePhysicalOrder(&state); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceTurn(&state); err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeSourceEvents(&state); err != nil {
		t.Fatal(err)
	}
	return state
}
func TestNativeReadinessSourceClockRequiresRealPlayerBeginNotPendingOrPhysicalFrame(t *testing.T) {
	state := nativeReadinessSourceEventState(t)
	before, _ := CanonicalStateJSON(state)
	if err := BeginNativeReadiness(&state, "human"); err == nil {
		t.Fatal("pending event/three-stage frame supplied real readiness callback")
	}
	after, _ := CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("denied readiness callback wrote history")
	}
	if err := beginNativeSourceEvent(&state); err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeReadiness(&state, "human"); err != nil {
		t.Fatal(err)
	}
	if err := BeginNativeReadiness(&state, "human"); err == nil {
		t.Fatal("same real invocation ran readiness twice")
	}
	if err := enterNativeSourceFrame(&state, NativeSourceStagePhysicalResolution, "human"); err != nil {
		t.Fatal(err)
	}
	if err := SetNativeReadinessLevel(&state, "human", "peace", false); err != nil {
		t.Fatal(err)
	}
	before, _ = CanonicalStateJSON(state)
	if err := SetNativeReadinessLevel(&state, "human", "alert", false); err == nil {
		t.Fatal("physical frame minted source GetRound clock")
	}
	after, _ = CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("missing source clock changed level")
	}
}
