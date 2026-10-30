package ai

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func researchPolicyProgram(t *testing.T, trust string) (*rules.OriginalAIProgram, *OriginalResearchPolicy) {
	t.Helper()
	files := originalPolicyTestFiles()
	files["strategies.txt"] = []byte(`BASE { Research ORDERED } OVERLAY { Research REVERSED }`)
	files["AdvanceLists.txt"] = []byte(`ORDERED { Advance Z Advance A } REVERSED { Advance A Advance Z }`)
	files["personalities.txt"] = []byte(`P { Trustworthiness:` + trust + ` }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Advance", IDs: []string{"Z", "A"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	strategy, _ := program.Strategy("BASE", nil)
	policy, err := CompileOriginalResearchPolicy(context.Background(), program, strategy, "P")
	if err != nil {
		t.Fatal(err)
	}
	return program, policy
}
func ownedResearchFixture(t *testing.T, trust string) (engine.State, *OriginalResearchPolicy) {
	t.Helper()
	state, _ := ownedGovernorBuildFixture(t)
	state.Cities = nil
	state.Revision = 0
	state.EventSequence = 0
	state.Phase.Turn = 1
	state.Phase.BaseRevision = 0
	program, policy := researchPolicyProgram(t, trust)
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	min := 2
	r.RandomPolicy = ctp2rng.Version
	r.ResearchCommandsVersion = rules.OriginalResearchCommandsVersion
	r.Constants.AdvanceChoicesMin = &min
	r.ResearchOffers = &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: 2}
	r.Advances = []rules.RuntimeAdvanceDefinition{{ID: "A", SourceIndex: 1, Cost: 1}, {ID: "Z", SourceIndex: 2, Cost: 99}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.AIControl.CatalogHash = program.ContentHash()
	rng := ctp2rng.New(123)
	state.RetailRNG = &rng
	none := ""
	state, err = engine.InitializePlayerResearchOffers(context.Background(), state, "own", &none)
	if err != nil {
		t.Fatal(err)
	}
	return state, policy
}
func TestOwnedResearchNativeOfferedOrderPinnedChaoticTraitActualOrdinaryCommand(t *testing.T) {
	state, policy := ownedResearchFixture(t, "Chaotic")
	in := ownedRallyPassInput(t, state)
	step, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !step.Known || step.AdvanceID != "Z" || step.Command == nil || step.Command.Type != engine.CommandSetResearch {
		t.Fatalf("source expensive-first native research/chaotic independent stop branch: %+v/%v", step, err)
	}
	calls := state.RetailRNG.Calls
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-research-choice"), RNG: noSettlementCheckpointRNG{}}
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "source-native-research", ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload}, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := engine.CanonicalStateJSON(next)
	next, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	same, err := PlanOwnedResearch(context.Background(), ownedRallyPassInput(t, next), policy)
	if err != nil || !same.Known || same.AdvanceID != "Z" || same.Command != nil || next.RetailRNG.Calls != calls {
		t.Fatal("actual ordinary preference not recognized/no-RNG after restart", err)
	}
}
func TestOriginalResearchBindsAdvanceListOverlayAndTrustWithoutCallerSubstitution(t *testing.T) {
	for _, trust := range []string{"Chaotic", "Lawful", "Neutral"} {
		t.Run(trust, func(t *testing.T) {
			program, policy := researchPolicyProgram(t, trust)
			if !reflect.DeepEqual(policy.Order(), []string{"Z", "A"}) {
				t.Fatal("source list order changed")
			}
			copy := policy.Order()
			copy[0] = "changed"
			if policy.Order()[0] != "Z" {
				t.Fatal("mutable source preference exposed")
			}
			facts := []retail.ResearchAdvance{{ID: "Z", Researchable: true}, {ID: "A", Researchable: true}}
			for _, duration := range []int{20, 21, 50, 51} {
				got, err := SelectOriginalResearch(context.Background(), policy, facts, []retail.ResearchStop{{PartnerOrdinal: 1, AdvanceID: "Z", Active: true, Duration: duration}})
				want := "A"
				if trust == "Chaotic" || duration > 20 {
					want = "Z"
				}
				if err != nil || got != want {
					t.Fatal("pinned native trust/exact else-if stop boundary", trust, duration, got, err)
				}
			}
			strategy, _ := program.Strategy("BASE", []string{"OVERLAY"})
			over, err := CompileOriginalResearchPolicy(context.Background(), program, strategy, "P")
			if err != nil || !reflect.DeepEqual(over.Order(), []string{"A", "Z"}) {
				t.Fatal("active source list pointer overlay lost", err)
			}
		})
	}
}
func TestOwnedResearchUnknownStopsNeverBecomeEmptyAndManualAvailableNeverBecomesNativeOffers(t *testing.T) {
	state, policy := ownedResearchFixture(t, "Lawful")
	in := ownedRallyPassInput(t, state)
	step, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || step.Known || !step.StopsRequired || step.Command != nil {
		t.Fatal("missing stop-research matrix became empty/known selection", step, err)
	}
	// Missing native cache must not use ordinary/manual prerequisite options.
	in.Projection.Research.NativeOffers = nil
	step, err = PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || step.Known || step.Command != nil {
		t.Fatal("manual Available substituted for missing native CanResearch", err)
	}
}
