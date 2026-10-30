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

// CtpAi::BeginTurn 1380-1545: old government/PW/science/research,
// Diplomat::NextStrategicState merges new overlays, THEN readiness. Seed123,
// turn76, constructor MILITARY, source fixture OLD58/100/Z/alert -> HIGH0/0/A/war.
// Literal commands must use OLD until the next invocation; no binary oracle.
func earlyCadenceFixture(t *testing.T) (engine.State, *rules.OriginalAIProgram) {
	t.Helper()
	state, _ := ownedFiscalFixture(t)
	files := originalPolicyTestFiles()
	files["personalities.txt"] = []byte(`ZERO {} LEADER { Exploration:Minimal Expansion:Average Discovery:Military Conquest:Neutral Trustworthiness:Chaotic Alignment:Good }`)
	files["AdvanceLists.txt"] = []byte(`OLD_LIST { Advance Z Advance A } NEW_LIST { Advance A Advance Z }`)
	files["strategies.txt"] = []byte(`STRATEGY_MILITARIST_DEFAULT { Government NEXT_G PublicWorksPercent 58 SciencePercent 100 Research OLD_LIST ReadinessLevel 1 } STRATEGY_DEFENSE_VERY_HIGH { PublicWorksPercent 0 SciencePercent 0 Research NEW_LIST ReadinessLevel 2 } STRATEGY_DEFENSE_NONE {} STRATEGY_EXPLORE_NEAR {} STRATEGY_SETTLE_COMPACT {} STRATEGY_BARBARIAN {}`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Advance", IDs: []string{"Z", "A"}}, {Kind: "Government", IDs: []string{"NEXT_G"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	r, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	cap := 50
	profile := &rules.RuntimeGovernmentEligibility{Version: rules.OriginalGovernmentEligibilityVersion, ObsoleteBy: []string{}}
	for i := range r.Governments {
		r.Governments[i].Eligibility = profile
	}
	r.Governments = append(r.Governments, rules.RuntimeGovernmentDefinition{ID: "NEXT_G", TooManyCitiesThreshold: 100, MaxSciencePercent: &cap, Fiscal: &rules.RuntimeGovernmentFiscal{Version: rules.OriginalGovernmentFiscalVersion, MaxScienceRate: .5}, Eligibility: profile})
	raw, hash, err := rules.CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules.Definitions = raw
	state.Rules.ContentHash = hash
	state.AIControl.RulesHash = hash
	state.AIControl.CatalogHash = program.ContentHash()
	state.Phase.Turn = 76
	for i := range state.Nations {
		if state.Nations[i].ID == "own" {
			state.Nations[i].Readiness = "peace"
		}
	}
	return state, program
}
func earlyCadenceRestart(t *testing.T, state engine.State) engine.State {
	t.Helper()
	raw, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
func earlyCadenceSources() engine.Sources {
	return engine.Sources{Clock: testkit.NewFakeClock(time.Unix(100, 0)), IDs: testkit.NewIDSource("early-cadence"), RNG: noSettlementCheckpointRNG{}}
}

func TestEarlyCadenceActualPreviousPolicyCommandsRestartCASAndNewReadiness(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	calls := state.RetailRNG.Calls
	in := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	facts := strategicPolicyFacts()
	facts.Round = 76
	bound, err := BindEarlyCadenceFacts(ctx, in, facts)
	if err != nil {
		t.Fatal(err)
	}
	req := EarlyCadenceRequest{Constructor: &constructor, Facts: &bound}
	want := []string{engine.CommandSetGovernment, engine.CommandSetPublicWorksRate, engine.CommandSetScienceRate, engine.CommandSetResearch, engine.CommandSetReadiness}
	var types []string
	for n := 0; n < 6; n++ {
		in = ownedRallyPassInput(t, state)
		bound, err = BindEarlyCadenceFacts(ctx, in, facts)
		if err != nil {
			t.Fatal(err)
		}
		req.Facts = &bound
		step, err := PlanEarlyCadence(ctx, in, program, req)
		if err != nil {
			t.Fatal(err)
		}
		if step.Done {
			if n != 5 || step.Command != nil {
				t.Fatal("premature or repeated source callback", n, step)
			}
			batch, err := NewControllerWorkBatch(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			if err = batch.Append(ctx, step.Work); err != nil {
				t.Fatal(err)
			}
			work, err := batch.Checkpoint(ctx)
			if err != nil {
				t.Fatal(err)
			}
			next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-terminal-pass", ActorPlayerID: "own", Type: engine.CommandPass, AI: work}, state.Rules, earlyCadenceSources())
			if err != nil {
				t.Fatal(err)
			}
			state = earlyCadenceRestart(t, next)
			break
		}
		if step.Command == nil || !step.Known || step.Command.Type != want[n] {
			t.Fatalf("source callback%d=%+v want%s", n, step, want[n])
		}
		types = append(types, step.Command.Type)
		// Every command uses original CAS even when receipt and no-command phases
		// were staged together. Rejected mechanics and stale CAS commit neither.
		batch, err := NewControllerWorkBatch(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if err = batch.Append(ctx, step.Work); err != nil {
			t.Fatal(err)
		}
		work, err := batch.Checkpoint(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if work.ExpectedSequence != step.Work.ExpectedSequence {
			t.Fatal("pure phases consumed separate CAS")
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: work}
		bad := command
		bad.Payload = json.RawMessage(`"invalid-body"`)
		before, _ := engine.CanonicalStateJSON(state)
		if _, _, _, err = engine.Apply(state, bad, state.Rules, earlyCadenceSources()); err == nil {
			t.Fatal("ordinary rejected body accepted")
		}
		after, _ := engine.CanonicalStateJSON(state)
		if string(before) != string(after) {
			t.Fatal("rejected body changed source memory/state")
		}
		next, events, result, err := engine.Apply(state, command, state.Rules, earlyCadenceSources())
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err = engine.Apply(next, command, next.Rules, earlyCadenceSources()); err == nil {
			t.Fatal("stale original CAS accepted")
		}
		state = earlyCadenceRestart(t, next)
		// Issuance and matching target alone NEVER prove the prior body succeeded.
		pending, err := PlanEarlyCadence(ctx, ownedRallyPassInput(t, state), program, EarlyCadenceRequest{})
		if err != nil || pending.Known || pending.Command != nil {
			t.Fatal("command insertion/current scalar claimed outcome", pending, err)
		}
		outcome, err := EarlyCadenceOutcomeFromBody(ctx, ownedRallyPassInput(t, state), command, events[0], result)
		if err != nil {
			t.Fatal(err)
		}
		req = EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{outcome}}
	}
	if !reflect.DeepEqual(types, want) {
		t.Fatal(types)
	}
	memory, err := StrategicCheckpointFromWork(ctx, ownedRallyPassInput(t, state))
	if err != nil || memory == nil {
		t.Fatal(err)
	}
	if memory.Phase != EarlyCadenceDone || memory.Current.Composition.Overlays == nil {
		t.Fatal("new retained strategy not durable", memory)
	}
	for _, nation := range state.Nations {
		if nation.ID == "own" && (*nation.PublicWorksPercent != 58 || *nation.SciencePercent != 50 || nation.ResearchTargetID != "Z" || nation.Readiness != "war") {
			t.Fatal("new strategy leaked backward or readiness used old", nation)
		}
	}
	if state.RetailRNG.Calls != calls {
		t.Fatal("cadence added RNG")
	}
}
