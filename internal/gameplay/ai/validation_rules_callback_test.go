package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

// Static preparation is local to each validation, not an approval carried
// across the borrowed verifier boundary. A same-hash changed pin must re-admit.
func TestValidationRulesDoNotSurviveVerifierPinMutation(t *testing.T) {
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
	if len(state.Rules.Definitions) == 0 {
		t.Fatal("fixture requires actual pinned definitions")
	}
	original := state.Rules.Definitions[0]
	sources := earlyCadenceSources()
	called := false
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { called = true; state.Rules.Definitions[0] = '!'; return nil }
	_, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: issued.CommandID, ActorPlayerID: "own", Type: issued.Command.Type, Payload: issued.Command.Payload, AI: issued.Work}, state.Rules, sources)
	state.Rules.Definitions[0] = original // Undo only the hostile callback's own write.
	if !called || err == nil || len(events) != 0 {
		t.Fatal("validation preparation survived changed-pin callback", called, err, len(events))
	}
	after, err := engine.CanonicalStateJSON(state)
	if err != nil || string(before) != string(after) {
		t.Fatal("rejected changed pin published work/body/RNG", err)
	}
}
