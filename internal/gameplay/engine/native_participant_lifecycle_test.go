package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeParticipantLifecycleFixture(t *testing.T) State {
	t.Helper()
	state := nativeParticipantConstructorFixture(t)
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := rules.DecodeOriginalAI(runtime.NativeController.Catalog, runtime.NativeController.CatalogHash)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	// Recompile SOURCE fixture input, not a manufactured retained hash. Actual
	// catalog canonical data retains records, so use its original record source.
	for _, name := range rules.OriginalAIFilenames() {
		files[name] = []byte(`R {}`)
	}
	files["personalities.txt"] = []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`)
	files["strategies.txt"] = []byte(`STRATEGY_BARBARIAN { SciencePercent 40 } STRATEGY_DIPLOMATIC_DEFAULT { SciencePercent 60 }`)
	catalog, err = rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeController.Catalog, runtime.NativeController.CatalogHash = raw, hash
	runtime.NativeController.Version = rules.NativeParticipantLifecycleVersion
	runtime.NativePersonalities.CatalogHash = hash
	definitions, pin, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions, state.Rules.ContentHash = definitions, pin
	state.AIControl.CatalogHash, state.AIControl.RulesHash = hash, pin
	return state
}

func TestNativeParticipantLifecycleBirthRetainsActualPolicyForHumanAIAndLegacyOmission(t *testing.T) {
	state := nativeParticipantLifecycleFixture(t)
	for index, controller := range []string{ControllerHuman, ControllerAI} {
		actor := []string{"human", "robot"}[index]
		next, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: index + 1, Controller: controller, Gender: rules.NativeGenderFemale})
		if err != nil {
			t.Fatal(err)
		}
		state = next
		cursor, err := OwnNativeParticipantCursor(state, actor)
		if err != nil || cursor == nil || cursor.Phase != NativeParticipantPhaseBegin || cursor.Invocation != 1 || cursor.Turn != 1 || cursor.Genesis.Turn != 1 || cursor.Genesis.Revision != 0 || cursor.Genesis.Sequence != 0 || cursor.CurrentStrategy.Base != "STRATEGY_DIPLOMATIC_DEFAULT" || cursor.Genesis.InitialStrategy.Base != "STRATEGY_DIPLOMATIC_DEFAULT" || len(cursor.CurrentStrategy.Overlays) != 0 {
			t.Fatal("not actual constructor policy/cursor", cursor, err)
		}
		cursor.CurrentStrategy.Base = "forged"
		again, _ := OwnNativeParticipantCursor(state, actor)
		if again.CurrentStrategy.Base != "STRATEGY_DIPLOMATIC_DEFAULT" {
			t.Fatal("owned cursor aliases canonical policy")
		}
	}
	legacy := nativeParticipantConstructorFixture(t)
	next, err := ConstructNativeParticipant(context.Background(), legacy, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := OwnNativeParticipantCursor(next, "human")
	if err != nil || cursor != nil {
		t.Fatal("constructor-only profile silently migrated to source lifecycle", cursor, err)
	}
}

func TestNativeParticipantLifecycleCannotReplacePersistedBirthOnIdentityMiss(t *testing.T) {
	state := nativeParticipantLifecycleFixture(t)
	state, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	runtime := mustNativeBirthRuntime(t, state)
	program, err := runtime.NativeController.Program()
	if err != nil {
		t.Fatal(err)
	}
	nationForID(&state, "nation-human").NativeIdentity = nil
	if err := InitializeNativePlayerIdentity(&state, "human", rules.NativeGenderFemale, program); err == nil {
		t.Fatal("missing identity authorized replacing an existing actual source birth cursor")
	}
}

func TestNativeParticipantLifecycleCanonicalNamespaceCannotAliasAnotherNation(t *testing.T) {
	state := nativeParticipantLifecycleFixture(t)
	for i, actor := range []string{"human", "robot"} {
		var err error
		state, err = ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: actor, NationID: "nation-" + actor, CivilizationID: "CIV", NativeIndex: i + 1, Controller: ControllerHuman})
		if err != nil {
			t.Fatal(err)
		}
	}
	nationForID(&state, "nation-robot").NativeParticipant = cloneNativeParticipantCursor(nationForID(&state, "nation-human").NativeParticipant)
	if err := ValidateState(state); err == nil {
		t.Fatal("canonical namespace accepted another nation's source cursor")
	}
}

func TestNativeParticipantLifecycleClosedNestedStrategyCodec(t *testing.T) {
	state := nativeParticipantLifecycleFixture(t)
	state, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := OwnNativeParticipantCursor(state, "human")
	raw, err := json.Marshal(cursor)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	var strategy map[string]json.RawMessage
	if err := json.Unmarshal(object["current_strategy"], &strategy); err != nil {
		t.Fatal(err)
	}
	strategy["invented_mask"] = json.RawMessage(`true`)
	object["current_strategy"], _ = json.Marshal(strategy)
	forged, _ := json.Marshal(object)
	var decoded NativeParticipantCursor
	if err := json.Unmarshal(forged, &decoded); err == nil {
		t.Fatal("unknown nested strategy fields disappeared before canonical source admission")
	}
}

func TestNativeParticipantLifecycleLateActualBirthAndRestartDoNotBackfill(t *testing.T) {
	state := nativeParticipantLifecycleFixture(t)
	state, err := ConstructNativeParticipant(context.Background(), state, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	state.Phase.Turn, state.Revision, state.EventSequence = 9, 42, 71
	state.Barbarians = &BarbarianState{PlayerID: "real-managed-neutral"}
	if err := ensureBarbarianActor(&state, mustNativeBirthRuntime(t, state)); err != nil {
		t.Fatal(err)
	}
	cursor, err := OwnNativeParticipantCursor(state, "real-managed-neutral")
	if err != nil || cursor == nil || cursor.Genesis.Turn != 9 || cursor.Genesis.Revision != 42 || cursor.Genesis.Sequence != 71 || cursor.CurrentStrategy.Base != "STRATEGY_BARBARIAN" || cursor.Phase != NativeParticipantPhaseBegin || cursor.Invocation != 1 {
		t.Fatal("late actual source genesis", cursor, err)
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	again, err := OwnNativeParticipantCursor(restored, "real-managed-neutral")
	if err != nil || again.Genesis.Revision != 42 || again.Genesis.Sequence != 71 || again.Genesis.Turn != 9 {
		t.Fatal("actual birth frontier changed on restart", again, err)
	}
	// Missing previously persisted canonical lifecycle is unavailable history, not
	// permission to run a new birth constructor at this late observation.
	nationForID(&restored, "nation-human").NativeParticipant = nil
	if _, err := OwnNativeParticipantCursor(restored, "human"); err == nil {
		t.Fatal("missing old native lifecycle silently inferred")
	}
}
