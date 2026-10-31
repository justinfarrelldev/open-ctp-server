package engine

import (
	"context"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"strings"
	"testing"
)

func configureReadinessReviewProfile(runtime *rules.RuntimeRules) {
	profile := &rules.RuntimeNativeReadiness{Version: rules.NativeReadinessVersion, GovernmentSourceHash: strings.Repeat("a", 64), Governments: []rules.NativeReadinessGovernment{}}
	for n, g := range runtime.Governments {
		profile.Governments = append(profile.Governments, rules.NativeReadinessGovernment{ID: g.ID, SourceIndex: n, PeaceHP: .5, AlertHP: .8, WarHP: 1, TurnsToNewReadiness: 20, PeaceHPDeclared: true, AlertHPDeclared: true, WarHPDeclared: true, TurnsDeclared: true})
	}
	runtime.NativeReadiness = profile
}
func TestNativeReadinessActualParticipantConstructorInitializesRawCacheAtInitialBirth(t *testing.T) {
	state := nativeParticipantLifecycleFixture(t)
	runtime := mustNativeBirthRuntime(t, state)
	configureReadinessReviewProfile(runtime)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(*runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash, state.AIControl.RulesHash = raw, hash, hash
	for n, actor := range []string{"human", "robot"} {
		controller := []string{ControllerHuman, ControllerAI}[n]
		next, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: n + 1, Controller: controller, Gender: rules.NativeGenderFemale})
		if err != nil {
			t.Fatal(actor, err)
		}
		value, err := SourceReadinessHPModifier(next, actor)
		if err != nil || value != 1 {
			t.Fatal("actual source constructor left raw readiness unknown", actor, value, err)
		}
		p := nationForID(&next, "nation-"+actor).NativeEconomy.Readiness
		if p.CreatedTurn != state.Phase.Turn || p.TurnStarted != -1 || p.Delta != 0 || p.Begun {
			t.Fatal("fabricated readiness chronology", p)
		}
		bytes, err := CanonicalStateJSON(next)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeCanonicalStateJSON(bytes); err != nil {
			t.Fatal(err)
		}
		state = next
	}
}

func TestNativeReadinessActualLateRuinBirthInitializesRawCache(t *testing.T) {
	state := nativeLatePhysicalBirthFixture(t, configureReadinessReviewProfile)
	body, _ := json.Marshal(map[string]any{"unit_id": "traveller", "path": []string{fmtTile(1, 1)}})
	next, _, _, err := Apply(state, Command{SchemaVersion: CommandSchemaV1, ID: "actual-late-readiness", ActorPlayerID: "human", Type: CommandMoveUnit, Payload: body}, state.Rules, fixtureSources())
	if err != nil {
		t.Fatal(err)
	}
	value, err := SourceReadinessHPModifier(next, "actual-managed-neutral")
	if err != nil || value != 1 {
		t.Fatal("actual late source constructor left readiness unknown", value, err)
	}
	p := nationForID(&next, "nation-barbarian").NativeEconomy.Readiness
	if p.CreatedTurn != 9 || p.TurnStarted != -1 || p.Delta != 0 || p.Begun {
		t.Fatal("late readiness birth backfilled", p)
	}
}
