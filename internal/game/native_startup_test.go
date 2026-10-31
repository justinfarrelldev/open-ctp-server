package game

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func actualNativeStartupPin(t *testing.T) engine.RulesPin {
	t.Helper()
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select explicit read-only original-schema installation")
	}
	directory := filepath.Join(root, "ctp2_data/default/gamedata")
	db, err := rules.LoadRetailRulesWithOriginalOrders(directory)
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(db)
	runtime.RandomPolicy = ctp2rng.Version
	runtime.PlayerIndexVersion = rules.OriginalPlayerIndexVersion
	for i := range runtime.StartingAdvances.Difficulties {
		runtime.StartingAdvances.Difficulties[i].Effects.ControllerPolicy = rules.ControllerNeutralDifficultyV1
	}
	runtime.NativeEconomy, err = rules.ImportNativeEconomyV2(directory, runtime)
	if err != nil {
		t.Fatal(err)
	}
	minimum := *db.Constants.AdvanceChoicesMin
	runtime.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: minimum}
	runtime.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	refs, err := rules.LoadOriginalAIReferences(directory)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := rules.LoadOriginalAI(filepath.Join(root, "ctp2_data/default/aidata"), refs)
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	rawCivilizations, err := os.ReadFile(filepath.Join(directory, "civilisation.txt"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativePersonalities, err = rules.ImportNativeCivilizationPersonalities(rawCivilizations, program)
	if err != nil {
		t.Fatal(err)
	}
	source, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeController = &rules.RuntimeNativeController{Version: rules.NativeParticipantLifecycleVersion, Catalog: source, CatalogHash: hash, GovernmentOrder: []string{}}
	for _, government := range db.Governments {
		runtime.NativeController.GovernmentOrder = append(runtime.NativeController.GovernmentOrder, government.ID)
	}
	runtime.ManagementTimingVersion = rules.OriginalManagementTimingVersion
	runtime.NativePhysicalOrderVersion = rules.NativePhysicalOrderVersion
	runtime.NativeTurnLifecycleVersion = rules.NativeTurnLifecycleVersion
	definitions, pin, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rules.CompileRuntime(definitions, pin); err != nil {
		t.Fatal(err)
	}
	return engine.RulesPin{Version: runtime.CompatibilityVersion, Definitions: definitions, ContentHash: pin}
}

func TestActualNativeStartupConstructsAllGenesesBeforePhysicalAppendAndCanonicalSort(t *testing.T) {
	pin := actualNativeStartupPin(t)
	snapshot := startingAdvanceSnapshot()
	snapshot.GameID = 771
	original := ctp2rng.New(123)
	snapshot.Turn.OriginalRNG = &original
	players := []GamePlayer{{AccountID: 8, Country: "Greeks", Controller: engine.ControllerAI}, {AccountID: 7, Country: "Romans", Controller: engine.ControllerHuman}}
	options := NativeConstructionOptions{NeutralPlayerID: "account-900", Genders: map[int64]string{7: rules.NativeGenderFemale, 8: rules.NativeGenderMale}}
	for _, mode := range []string{turns.ModeSequential, turns.ModeLongTurn, turns.ModeSimultaneous, turns.ModeHybrid} {
		state, err := initialGameplayStateWithNativeSetup(context.Background(), snapshot, mode, pin, players, options)
		if err != nil {
			t.Fatal(mode, err)
		}
		if state.Revision != 0 || state.EventSequence != 0 || state.NativeDiplomaticGenesis == nil || state.NativePhysicalOrder == nil || state.NativeSourceTurn == nil || len(state.Units) != 2 || len(state.Armies) != 2 || state.Barbarians == nil || state.Barbarians.PlayerID != "account-900" {
			t.Fatal("not genuine complete before-first-action constructor", mode, state.Revision, state.EventSequence)
		}
		for _, actor := range []string{"account-7", "account-8"} {
			identity, err := engine.OwnNativePlayerIdentity(state, actor)
			if err != nil || identity == nil || identity.CreatedTurn != 1 {
				t.Fatal("actual constructor identity", identity, err)
			}
			cursor, err := engine.OwnNativeParticipantCursor(state, actor)
			if err != nil || cursor == nil || cursor.Genesis.Revision != 0 || cursor.Genesis.Sequence != 0 || cursor.Invocation != 1 || cursor.Phase != engine.NativeParticipantPhaseBegin {
				t.Fatal("not actual unrun retained policy", cursor, err)
			}
			born, err := engine.OwnNativeDiplomaticGenesis(state, actor)
			if err != nil || born == nil || born.BirthTurn != 1 || born.BirthRevision != 0 || born.BirthSequence != 0 {
				t.Fatal("diplomacy inferred after first command", born, err)
			}
			ids, err := engine.SourceActorUnitRoster(state, actor)
			if err != nil || len(ids) != 1 {
				t.Fatal("initial actual physical append lost", ids, err)
			}
			view, err := visibility.ProjectContext(context.Background(), state, actor)
			if err != nil || view.OwnNativeParticipant == nil || view.OwnDiplomaticGenesis == nil {
				t.Fatal("owned ctor projection unavailable", err)
			}
			if view.OwnNativeParticipant.PlayerID != actor || view.OwnDiplomaticGenesis.PlayerID != actor {
				t.Fatal("foreign canonical constructor leaked")
			}
		}
		template := state.Barbarians.NationTemplate
		if template == nil || template.NativeIdentity != nil || template.NativeEconomy != nil || template.NativeParticipant != nil {
			t.Fatal("dormant source0 template fabricated a live birth history")
		}
		if original.Calls != 0 || snapshot.Turn.OriginalRNG.Calls != 0 {
			t.Fatal("actual constructor mutated original world RNG")
		}
		raw, err := engine.CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := engine.DecodeCanonicalStateJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		again, err := engine.CanonicalStateJSON(loaded)
		if err != nil || !bytes.Equal(raw, again) {
			t.Fatal("native actual constructor changed on restart", err)
		}
	}
}

func TestActualNativeStartupRejectsPlaceholderNeutralAndCanceledConstruction(t *testing.T) {
	pin := actualNativeStartupPin(t)
	snapshot := startingAdvanceSnapshot()
	snapshot.GameID = 771
	players := []GamePlayer{{AccountID: 7, Country: "Romans"}, {AccountID: 8, Country: "Greeks", Controller: engine.ControllerAI}}
	if _, err := initialGameplayStateWithNativeSetup(context.Background(), snapshot, "sequential", pin, players, NativeConstructionOptions{}); err == nil {
		t.Fatal("native source identity fabricated without actual provisioned managed neutral ID")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := initialGameplayStateWithNativeSetup(ctx, snapshot, "sequential", pin, players, NativeConstructionOptions{NeutralPlayerID: "account-900"}); err == nil {
		t.Fatal("canceled actual constructor published a partial native game")
	}
}

func TestActualNativeStartupTwelveStarterAppendOrderIsNotCanonicalIDOrder(t *testing.T) {
	pin := actualNativeStartupPin(t)
	snapshot := startingAdvanceSnapshot()
	snapshot.GameID = 771
	snapshot.Config.StartingSettlers = 12
	state, err := initialGameplayStateWithNativeSetup(context.Background(), snapshot, turns.ModeSequential, pin, []GamePlayer{{AccountID: 8, Country: "Greeks", Controller: engine.ControllerAI}, {AccountID: 7, Country: "Romans"}}, NativeConstructionOptions{NeutralPlayerID: "account-900"})
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range []int{7, 8} {
		want := make([]string, 12)
		for n := range want {
			want[n] = fmt.Sprintf("settler-%d-%d", account, n+1)
		}
		actor := fmt.Sprintf("account-%d", account)
		actual, err := engine.SourceActorUnitRoster(state, actor)
		baseline, baselineErr := engine.OwnNativeObserverLifecycleBaseline(state, actor)
		if err != nil || baselineErr != nil || baseline == nil || !reflect.DeepEqual(actual, want) || !reflect.DeepEqual(baseline.UnitIDs, want) {
			t.Fatal("actual initial append/cohort order was inferred from sorted snapshot", actual, want, err, baselineErr)
		}
	}
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := engine.SourceActorUnitRoster(loaded, "account-7")
	if err != nil || ids[1] != "settler-7-2" || loaded.Units[1].ID != "settler-7-10" {
		t.Fatal("source order and canonical storage order were conflated", ids, loaded.Units[1].ID, err)
	}
}
