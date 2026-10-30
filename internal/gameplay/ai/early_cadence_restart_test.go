package ai

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Runs actual ordinary bodies; callers can stop at a body boundary or attach the
// final source-pure completion to a REAL ordinary pass, never bookkeeping noop.
func runEarlyCadenceBodies(t *testing.T, state engine.State, program *rules.OriginalAIProgram, constructor bool, stop string, reconciliation ...string) (engine.State, []string, *EarlyCadenceOutcome) {
	t.Helper()
	ctx := context.Background()
	var request EarlyCadenceRequest
	if constructor {
		c, err := BindEarlyCadenceConstructor(ctx, ownedRallyPassInput(t, state), program, "LEADER")
		if err != nil {
			t.Fatal(err)
		}
		request.Constructor = &c
		if len(reconciliation) > 0 {
			request.ReconciliationVersion = reconciliation[0]
		}
	}
	commands := []string{}
	for n := 0; n < 7; n++ {
		in := ownedRallyPassInput(t, state)
		facts := strategicPolicyFacts()
		facts.Round = int64(in.Projection.Turn)
		if !constructor {
			facts.MaximumThreat = new(int64)
		}
		bound, err := BindEarlyCadenceFacts(ctx, in, facts)
		if err != nil {
			t.Fatal(err)
		}
		request.Facts = &bound
		step, err := PlanEarlyCadence(ctx, in, program, request)
		if err != nil {
			t.Fatal(err)
		}
		if step.Done {
			command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "early-real-pass-" + strconv.Itoa(in.Projection.Turn), ActorPlayerID: "own", Type: engine.CommandPass, AI: step.Work}
			next, _, _, err := engine.Apply(state, command, state.Rules, earlyCadenceSources())
			if err != nil {
				t.Fatal(err)
			}
			return earlyCadenceRestart(t, next), commands, nil
		}
		if !step.Known || step.Command == nil {
			t.Fatal("unexpected missing source facts", step)
		}
		command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}
		next, events, result, err := engine.Apply(state, command, state.Rules, earlyCadenceSources())
		if err != nil {
			t.Fatal(err)
		}
		state = earlyCadenceRestart(t, next)
		commands = append(commands, command.Type)
		outcome, err := EarlyCadenceOutcomeFromBody(ctx, ownedRallyPassInput(t, state), command, events[0], result)
		if err != nil {
			t.Fatal(err)
		}
		if command.Type == stop {
			return state, commands, &outcome
		}
		request = EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{outcome}}
	}
	t.Fatal("bounded source cadence did not finish")
	return state, nil, nil
}
func TestEarlyCadenceActualOldResearchBodyProofSurvivesLaterOrdinaryRetarget(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	state, _, outcome := runEarlyCadenceBodies(t, state, program, true, engine.CommandSetResearch)
	if outcome == nil {
		t.Fatal("missing actual body proof")
	}
	// The ACTUAL source Z selection happened. Another ordinary controller action
	// retargets to A before recovery; current target cannot reconstruct that past.
	next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-later-retarget", ActorPlayerID: "own", Type: engine.CommandSetResearch, Payload: json.RawMessage(`{"advance_id":"A"}`)}, state.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	state = earlyCadenceRestart(t, next)
	in := ownedRallyPassInput(t, state)
	waiting, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{})
	if err != nil || waiting.Known || waiting.Work != nil || waiting.Command != nil {
		t.Fatal("lost result inferred from today's different target", waiting, err)
	}
	facts, err := BindEarlyCadenceFacts(ctx, in, strategicPolicyFacts())
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Facts: &facts, Outcomes: []EarlyCadenceOutcome{*outcome}})
	if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetReadiness {
		t.Fatal("actual historical Z body did not preserve source chronology", step, err)
	}
	draft := in
	draft.Work = &step.Work.Next
	memory, err := StrategicCheckpointFromWork(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	proof := memory.Completed[3].Outcome
	if proof == nil || proof.CommandType != engine.CommandSetResearch || string(proof.Body.Payload) != `{"advance_id":"Z"}` || in.Projection.Research.TargetID != "A" {
		t.Fatal("past body proof replaced by current target", proof)
	}
}
func TestEarlyCadenceNextActualTurnUsesRetainedNewStrategyWithoutReloadingConstructor(t *testing.T) {
	ctx := context.Background()
	original, program := earlyCadenceFixture(t)
	var finalBytes []byte
	for run := 0; run < 2; run++ {
		state := earlyCadenceRestart(t, original)
		state, commands, _ := runEarlyCadenceBodies(t, state, program, true, "")
		if len(commands) != 5 {
			t.Fatal(commands)
		}
		firstMemory, err := StrategicCheckpointFromWork(ctx, ownedRallyPassInput(t, state))
		if err != nil {
			t.Fatal(err)
		}
		oldTokens := map[string]bool{}
		for _, completed := range firstMemory.Completed {
			if completed.Pending != nil {
				oldTokens[completed.Pending.CommandID] = true
			}
		}
		next, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-enemy-pass", ActorPlayerID: "enemy", Type: engine.CommandPass}, state.Rules, earlyCadenceSources())
		if err != nil {
			t.Fatal(err)
		}
		state = earlyCadenceRestart(t, next)
		if state.Phase.Turn != 77 {
			t.Fatal("fixture did not advance a REAL round", state.Phase)
		}
		state, commands, _ = runEarlyCadenceBodies(t, state, program, false, "")
		want := []string{engine.CommandSetPublicWorksRate, engine.CommandSetScienceRate, engine.CommandSetResearch}
		if !reflect.DeepEqual(commands, want) {
			t.Fatal("new strategy leaked backward or constructor reloaded next turn", commands)
		}
		in := ownedRallyPassInput(t, state)
		memory, err := StrategicCheckpointFromWork(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, completed := range memory.Completed {
			if completed.Pending != nil && oldTokens[completed.Pending.CommandID] {
				t.Fatal("new source turn resurrected prior ordinary command identity")
			}
		}
		if memory.Turn != 77 || memory.Constructor.Turn != 76 || memory.PreviousPolicy.PublicWorks == nil || *memory.PreviousPolicy.PublicWorks != 0 || len(memory.Current.Composition.Overlays) > 4 {
			t.Fatal("retained source memory/constructor lost", memory)
		}
		for _, nation := range state.Nations {
			if nation.ID == "own" && (*nation.PublicWorksPercent != 0 || *nation.SciencePercent != 0 || nation.ResearchTargetID != "A" || nation.Readiness != "war") {
				t.Fatal("actual next source early policy wrong", nation)
			}
		}
		raw, err := engine.CanonicalStateJSON(state)
		if err != nil {
			t.Fatal(err)
		}
		if run == 0 {
			finalBytes = raw
		} else if string(raw) != string(finalBytes) {
			t.Fatal("restart/replay state/RNG/work bytes differ")
		}
	}
}
