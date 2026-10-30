package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// CtpAi::BeginTurn has actual map/diplomacy work BEFORE NextStrategicState and
// periodic roads/public-works/endgame AFTER it but BEFORE readiness. The early
// adapter must yield at those source boundaries without prematurely issuing or
// persisting a readiness request. Turn76/seed123 fixed by source fixture.
func TestEarlyCadenceYieldsAtSourceIntegrationBoundaries(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	state, _, outcome := runEarlyCadenceBodies(t, state, program, true, engine.CommandSetResearch)
	input := ownedRallyPassInput(t, state)
	first, err := PlanEarlyCadence(ctx, input, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*outcome}, YieldBefore: EarlyCadenceSelection})
	if err != nil || !first.Known || first.Done || first.Command != nil || first.Yielded != EarlyCadenceSelection || first.Work == nil {
		t.Fatalf("source map/diplomacy boundary=%+v err=%v", first, err)
	}
	batch, err := NewControllerWorkBatch(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if err = batch.Append(ctx, first.Work); err != nil {
		t.Fatal(err)
	}
	staged := batch.Input()
	facts := strategicPolicyFacts()
	facts.Round = int64(staged.Projection.Turn)
	bound, err := BindEarlyCadenceFacts(ctx, staged, facts)
	if err != nil {
		t.Fatal(err)
	}
	second, err := PlanEarlyCadence(ctx, staged, program, EarlyCadenceRequest{Facts: &bound, YieldBefore: EarlyCadenceReadiness})
	if err != nil || !second.Known || second.Command != nil || second.Yielded != EarlyCadenceReadiness || second.Work == nil {
		t.Fatalf("source roads/PW/endgame boundary=%+v err=%v", second, err)
	}
	if err = batch.Append(ctx, second.Work); err != nil {
		t.Fatal(err)
	}
	memory, err := StrategicCheckpointFromWork(ctx, batch.Input())
	if err != nil || memory.Pending != nil || memory.Phase != EarlyCadenceReadiness {
		t.Fatal("readiness issued before intervening bodies", err)
	}
	work, err := batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A REAL interposed ordinary body carries source-pure boundary progress at
	// ONE original CAS. This is an interleaving/authority fixture, not a claim to
	// implement periodic road/endgame selection with a research retarget.
	command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-interposed-retarget", ActorPlayerID: "own", Type: engine.CommandSetResearch, Payload: json.RawMessage(`{"advance_id":"A"}`), AI: work}
	next, _, _, err := engine.Apply(state, command, state.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	next = earlyCadenceRestart(t, next)
	ready, err := PlanEarlyCadence(ctx, ownedRallyPassInput(t, next), program, EarlyCadenceRequest{})
	if err != nil || ready.Command == nil || ready.Command.Type != engine.CommandSetReadiness || string(ready.Command.Payload) != `{"readiness":"war"}` {
		t.Fatalf("fresh post-boundary readiness=%+v err=%v", ready, err)
	}
}
