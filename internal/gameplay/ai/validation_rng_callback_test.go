package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestValidationRNGVerifierMutationStillRequiresFreshSecondAdmission(t *testing.T) {
	state, program := earlyCadenceJournalFixture(t)
	rng := ctp2rng.New(99)
	state.RetailRNG = &rng
	var err error
	state, err = engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	constructor, err := BindEarlyCadenceConstructor(context.Background(), in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := PlanEarlyCadence(context.Background(), in, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	before, err := engine.CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	sources := earlyCadenceSources()
	called := false
	original := state.RetailRNG.First
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { called = true; state.RetailRNG.First = 100; return nil }
	_, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: issued.CommandID, ActorPlayerID: "own", Type: issued.Command.Type, Payload: issued.Command.Payload, AI: issued.Work}, state.Rules, sources)
	if !called || err == nil || len(events) != 0 {
		t.Fatal("borrowed RNG mutation crossed cached/fresh validation boundary", called, err, events)
	}
	state.RetailRNG.First = original // Undo ONLY the hostile callback's own write.
	after, err := engine.CanonicalStateJSON(state)
	if err != nil || string(before) != string(after) {
		t.Fatal("failed admission published additional work/body/RNG prefix", err)
	}
}
