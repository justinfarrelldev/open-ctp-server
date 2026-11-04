package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Review regression (already-green invariant): do NOT optimize Apply's second
// admission like the callback-free decoder. A verifier closure can mutate a
// caller-borrowed root after the first validation but before the owned clone.
func TestEvidenceVerifierBorrowedMutationStillRequiresCloneAdmission(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceJournalFixture(t)
	var err error
	state, err = engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	before, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	sources := earlyCadenceSources()
	called := false
	original := state.Phase.ActivePlayerOrder[0]
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { called = true; state.Phase.ActivePlayerOrder[0] = ""; return nil }
	_, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: issued.CommandID, ActorPlayerID: "own", Type: issued.Command.Type, Payload: issued.Command.Payload, AI: issued.Work}, state.Rules, sources)
	if !called || err == nil || len(events) != 0 {
		t.Fatal("borrowed callback mutation bypassed owned-clone admission", called, err, events)
	}
	state.Phase.ActivePlayerOrder[0] = original // Undo ONLY the hostile callback's own write.
	after, err := engine.CanonicalStateJSON(state)
	if err != nil || string(before) != string(after) {
		t.Fatal("failed admission published additional work/body/RNG prefix", err)
	}
}
