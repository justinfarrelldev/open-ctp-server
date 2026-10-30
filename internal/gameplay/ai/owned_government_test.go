package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/e2e/testkit"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func governmentProgram(t *testing.T) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["strategies.txt"] = []byte(`BASE { Government LOCKED Government SMALL Government OLD Government FIRST Government TIE } OVERLAY { Government LOCKED }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Government", IDs: []string{"LOCKED", "SMALL", "OLD", "FIRST", "TIE"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return program
}
func ownedGovernmentFixture(t *testing.T) (engine.State, *OriginalGovernmentPolicy) {
	t.Helper()
	state, _ := ownedGovernorBuildFixture(t)
	var runtime rules.RuntimeRules
	if err := json.Unmarshal(state.Rules.Definitions, &runtime); err != nil {
		t.Fatal(err)
	}
	profile := func(ids ...string) *rules.RuntimeGovernmentEligibility {
		return &rules.RuntimeGovernmentEligibility{Version: rules.OriginalGovernmentEligibilityVersion, ObsoleteBy: append([]string{}, ids...)}
	}
	runtime.Advances = []rules.RuntimeAdvanceDefinition{{ID: "missing", Cost: 1}, {ID: "known", Cost: 1}}
	runtime.Governments = []rules.RuntimeGovernmentDefinition{{ID: "CURRENT", TooManyCitiesThreshold: 10, Eligibility: profile()}, {ID: "LOCKED", EnableAdvanceID: "missing", TooManyCitiesThreshold: 10, Eligibility: profile()}, {ID: "SMALL", TooManyCitiesThreshold: 0, Eligibility: profile()}, {ID: "OLD", TooManyCitiesThreshold: 10, Eligibility: profile("known")}, {ID: "FIRST", TooManyCitiesThreshold: 1, ProductionPercent: 10, Eligibility: profile()}, {ID: "TIE", TooManyCitiesThreshold: 1, Eligibility: profile()}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	for n := range state.Nations {
		if state.Nations[n].ID == "own" {
			state.Nations[n].GovernmentID = "CURRENT"
			state.Nations[n].Advances = []string{"known"}
		}
	}
	program := governmentProgram(t)
	strategy, _ := program.Strategy("BASE", []string{"OVERLAY"})
	policy, err := CompileOriginalGovernmentPolicy(context.Background(), program, strategy)
	if err != nil {
		t.Fatal(err)
	}
	state.AIControl.CatalogHash = program.ContentHash()
	return state, policy
}

// ComputeBestGovernment chooses the first enabled/nonobsolete government whose
// threshold >= OWN city count; no rank/bonus optimization or record0 fallback.
func TestOwnedGovernmentSourceOrderActualCommandRestartAndCurrentCityLimit(t *testing.T) {
	state, policy := ownedGovernmentFixture(t)
	in := ownedRallyPassInput(t, state)
	if !reflect.DeepEqual(policy.Order(), []string{"LOCKED", "SMALL", "OLD", "FIRST", "TIE"}) {
		t.Fatal("source Government prefix overlay discarded inherited tail")
	}
	step, err := PlanOwnedGovernment(context.Background(), in, policy)
	if err != nil || !step.Known || step.GovernmentID != "FIRST" || step.Command == nil || step.Command.Type != engine.CommandSetGovernment {
		t.Fatalf("native preference/gates/current owner facts: %+v/%v", step, err)
	}
	sources := engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("native-government"), RNG: noSettlementCheckpointRNG{}}
	bad := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "locked-government", ActorPlayerID: "own", Type: step.Command.Type, Payload: []byte(`{"government_id":"LOCKED"}`)}
	if _, _, _, err := engine.Apply(state, bad, state.Rules, sources); err == nil {
		t.Fatal("ordinary authority accepted a missing enabling advance")
	}
	// Player::SetGovernmentType checks the enabling advance, NOT the AI's
	// preference-only obsolete/city-count filters. Preserve ordinary authority.
	manual := bad
	manual.ID = "manual-old-government"
	manual.Payload = []byte(`{"government_id":"OLD"}`)
	if _, _, _, err := engine.Apply(state, manual, state.Rules, sources); err != nil {
		t.Fatal("AI preference restriction leaked into ordinary government authority", err)
	}
	command := bad
	command.ID = "actual-government"
	command.Payload = step.Command.Payload
	next, _, _, err := engine.Apply(state, command, state.Rules, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := engine.CanonicalStateJSON(next)
	next, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	current := ownedRallyPassInput(t, next)
	same, err := PlanOwnedGovernment(context.Background(), current, policy)
	if err != nil || !same.Known || same.Command != nil || same.GovernmentID != "FIRST" {
		t.Fatal("accepted government not recognized without repeat command", err)
	}
	limit, known, err := ObserveOwnedGovernmentCityLimit(context.Background(), current)
	if err != nil || !known || limit != 1 {
		t.Fatal("current source government threshold not produced", limit, known, err)
	}
}
func TestOwnedGovernmentMissingFactsAndForeignPolicyNeverBecomeDefaultGovernment(t *testing.T) {
	for _, kind := range []string{"contract", "research", "current", "profile", "advertisement", "foreign-policy"} {
		t.Run(kind, func(t *testing.T) {
			state, policy := ownedGovernmentFixture(t)
			in := ownedRallyPassInput(t, state)
			switch kind {
			case "contract":
				in.Projection.Contract = nil
			case "research":
				in.Projection.Research = nil
			case "current":
				in.Projection.Diplomacy.GovernmentID = ""
			case "profile":
				for n := range in.Projection.Rules.Governments {
					in.Projection.Rules.Governments[n].Eligibility = nil
				}
			case "advertisement":
				in.Projection.LegalActions = nil
			case "foreign-policy":
				copy := *policy
				copy.hash = "other"
				policy = &copy
			}
			step, err := PlanOwnedGovernment(context.Background(), in, policy)
			if kind == "foreign-policy" {
				if err == nil {
					t.Fatal("foreign active policy accepted")
				}
			} else if err != nil || step.Known || step.Command != nil {
				t.Fatal("missing actual native government facts defaulted/skipped", err)
			}
		})
	}
}
