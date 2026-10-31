package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeReadinessActualParticipantConstructorCreatesOnlyFreshRetainedHP(t *testing.T) {
	for _, controller := range []string{ControllerHuman, ControllerAI} {
		t.Run(controller, func(t *testing.T) {
			state := nativeParticipantLifecycleFixture(t)
			rt, err := runtimeRulesForState(state)
			if err != nil {
				t.Fatal(err)
			}
			p := &rules.RuntimeNativeReadiness{Version: rules.NativeReadinessVersion, GovernmentSourceHash: strings.Repeat("a", 64)}
			for n, g := range rt.Governments {
				p.Governments = append(p.Governments, rules.NativeReadinessGovernment{ID: g.ID, SourceIndex: n, PeaceHP: .5, AlertHP: .8, WarHP: 1, TurnsToNewReadiness: 20, PeaceHPDeclared: true, AlertHPDeclared: true, WarHPDeclared: true, TurnsDeclared: true})
			}
			rt.NativeReadiness = p
			raw, hash, err := rules.CanonicalRuntimeDefinitions(*rt)
			if err != nil {
				t.Fatal(err)
			}
			state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
			born, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "actor", NationID: "nation-actor", CivilizationID: "CIV", NativeIndex: 1, Controller: controller, Gender: rules.NativeGenderMale})
			if err != nil {
				t.Fatal(err)
			}
			modifier, err := SourceReadinessHPModifier(born, "actor")
			if err != nil || modifier != 1 {
				t.Fatal("actual constructor omitted retained readiness", modifier, err)
			}
			cache := born.Nations[0].NativeEconomy.Readiness
			if cache == nil || cache.Delta != 0 || cache.Level != "war" || cache.TurnStarted != -1 || cache.Begun {
				t.Fatal("source fresh readiness fields", cache)
			}
		})
	}
}
