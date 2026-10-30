package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Source BeginTurn scalar cadence, seed123/turn1; positive accepted bodies are
// necessary even when scalar snapshots happen to match. Final ordinary gateway
// must authenticate raw work, not just the planner's structural validators.
func TestEvidenceGatewayQueuedBodyAndRejectionForgeryFailBeforeMechanics(t *testing.T) {
	for _, rejection := range []bool{false, true} {
		t.Run(map[bool]string{false: "body", true: "rejection"}[rejection], func(t *testing.T) {
			ctx := context.Background()
			state, program := earlyCadenceJournalFixture(t)
			var err error
			state, err = engine.InitializeAIEvidenceVerification(state)
			if err != nil {
				t.Fatal(err)
			}
			state.Phase.Mode = "simultaneous"
			in := ownedRallyPassInput(t, state)
			constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
			if err != nil {
				t.Fatal(err)
			}
			issued, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor})
			if err != nil {
				t.Fatal(err)
			}
			sources := earlyCadenceSources()
			calls := 0
			sources.VerifyAIEvidence = func(request engine.AIEvidenceRequest) error {
				calls++
				if len(request.Claims) > 0 {
					return errors.New("no actual historical body")
				}
				return nil
			}
			state, _, _, err = engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: issued.CommandID, ActorPlayerID: "own", Type: issued.Command.Type, Payload: issued.Command.Payload, AI: issued.Work}, state.Rules, sources)
			if err != nil || calls != 1 {
				t.Fatalf("birth %v calls%d", err, calls)
			}
			state = earlyCadenceRestart(t, state)
			in = ownedRallyPassInput(t, state)
			memory, err := StrategicCheckpointFromWork(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			pending := memory.Pending
			forged := EarlyCadenceOutcome{Schema: EarlyCadenceOutcomeVersion, Identity: in.Identity(), CommandID: pending.CommandID, CommandType: pending.Command.Type, Revision: in.Projection.Revision, Sequence: in.EventSequence, Turn: in.Projection.Turn}
			if rejection {
				forged.Rejection = &RejectionHistoryEntry{Revision: in.Projection.Revision, Sequence: in.EventSequence, Observation: engine.AIRejectionObservation{CommandType: pending.Command.Type, PlayerID: "own", Notification: engine.Notification{ID: "order-rejected:" + strings.Repeat("a", 64), PlayerID: "own", Kind: "order.rejected", Turn: in.Projection.Turn, CommandID: pending.CommandID}, CommandPayload: pending.Command.Payload}}
			} else {
				forged.Body = &EarlyCadenceBodyProof{EventType: engine.EventGovernmentChanged, Payload: pending.Command.Payload}
			}
			memory.Completed = append(memory.Completed, earlyCadenceCompletion{Phase: EarlyCadenceGovernment, Revision: in.Projection.Revision, Sequence: in.EventSequence, Pending: pending, Outcome: &forged})
			memory.Pending = nil
			memory.Phase = EarlyCadencePublicWorks
			draft := rawEarlyCadenceCheckpoint(t, in, memory)
			before, _ := engine.CanonicalStateJSON(state)
			work := &engine.AIWorkTransition{ExpectedSequence: in.Work.Sequence, ExpectedHash: in.Work.ContentHash, Next: *draft.Work}
			_, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "forged-proof-pass", ActorPlayerID: "own", Type: engine.CommandRoundComplete, AI: work}, state.Rules, sources)
			if err == nil || len(events) != 0 || calls != 2 {
				t.Fatalf("forged proof accepted: %v events%d calls%d", err, len(events), calls)
			}
			after, _ := engine.CanonicalStateJSON(state)
			if string(before) != string(after) {
				t.Fatal("rejection mutated state/work/RNG")
			}
		})
	}
}

func TestEvidenceGatewayPendingBirthMustBeAttachedActualOrdinaryCommand(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceJournalFixture(t)
	state, err := engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"unavailable", "pass", "token", "actor", "type", "payload", "noop"} {
		t.Run(kind, func(t *testing.T) {
			sources := earlyCadenceSources()
			sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
			command := engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: append(json.RawMessage(nil), step.Command.Payload...), AI: step.Work}
			switch kind {
			case "unavailable":
				sources.VerifyAIEvidence = nil
			case "pass":
				command.Type = engine.CommandPass
				command.Payload = nil
			case "token":
				command.ID = "unrelated"
			case "actor":
				command.ActorPlayerID = "enemy"
			case "type":
				command.Type = engine.CommandSetReadiness
				command.Payload = []byte(`{"readiness":"war"}`)
			case "payload":
				command.Payload = []byte(`{"government_id":"FISCAL_G"}`)
			case "noop":
				command.Type = engine.CommandNoop
				command.Payload = nil
			}
			if _, events, _, err := engine.Apply(state, command, state.Rules, sources); err == nil || len(events) != 0 {
				t.Fatal("fake pending birth accepted", kind, err)
			}
		})
	}
}

func TestEvidenceGatewayStrictSchemaCannotHideAdditionalOutcomeHistory(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceJournalFixture(t)
	state, err := engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	json.Unmarshal(step.Work.Next.Data, &root)
	var envelope controllerComponentEnvelope
	json.Unmarshal(root[strategicCheckpointWorkKey], &envelope)
	envelope.Data = append(envelope.Data[:len(envelope.Data)-1], []byte(`,"unhandled_outcomes":[{"claim":"not authenticated"}]}`)...)
	hash := sha256.Sum256(envelope.Data)
	envelope.SHA256 = hex.EncodeToString(hash[:])
	root[strategicCheckpointWorkKey], _ = json.Marshal(envelope)
	data, _ := json.Marshal(root)
	work := *step.Work
	work.Next, err = engine.NewAIPlayerWork(in.Projection.ViewerPlayerID, in.Projection.Turn, step.Work.Next.Sequence, data)
	if err != nil {
		t.Fatal(err)
	}
	sources := earlyCadenceSources()
	called := false
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { called = true; return nil }
	if _, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: &work}, state.Rules, sources); err == nil || called {
		t.Fatal("new unhandled evidence schema silently accepted", err, called)
	}
}

func TestEvidenceGatewayCancelledVerifierDoesNotUseIDsRNGOrCommit(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceJournalFixture(t)
	state, err := engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	sources := earlyCadenceSources()
	sources.IDs = evidenceForbiddenIDs{t}
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return context.Canceled }
	before, _ := engine.CanonicalStateJSON(state)
	if _, events, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}, state.Rules, sources); !errors.Is(err, context.Canceled) || events != nil {
		t.Fatal("cancelled verifier published work", err)
	}
	after, _ := engine.CanonicalStateJSON(state)
	if string(before) != string(after) {
		t.Fatal("cancelled verifier mutated state/work/RNG")
	}
}

type evidenceForbiddenIDs struct{ t *testing.T }

func (i evidenceForbiddenIDs) Next() string {
	i.t.Fatal("ID consumed before evidence authentication")
	return ""
}

func TestEvidenceGatewayPendingMissingClockIsNotKnownZero(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceJournalFixture(t)
	state, err := engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	in := ownedRallyPassInput(t, state)
	c, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &c})
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]json.RawMessage
	json.Unmarshal(step.Work.Next.Data, &root)
	var envelope controllerComponentEnvelope
	json.Unmarshal(root[strategicCheckpointWorkKey], &envelope)
	var fields map[string]json.RawMessage
	json.Unmarshal(envelope.Data, &fields)
	var pending map[string]json.RawMessage
	json.Unmarshal(fields["pending"], &pending)
	delete(pending, "revision")
	fields["pending"], _ = json.Marshal(pending)
	envelope.Data, _ = json.Marshal(fields)
	hash := sha256.Sum256(envelope.Data)
	envelope.SHA256 = hex.EncodeToString(hash[:])
	root[strategicCheckpointWorkKey], _ = json.Marshal(envelope)
	data, _ := json.Marshal(root)
	work := *step.Work
	work.Next, err = engine.NewAIPlayerWork(in.Projection.ViewerPlayerID, in.Projection.Turn, step.Work.Next.Sequence, data)
	if err != nil {
		t.Fatal(err)
	}
	sources := earlyCadenceSources()
	called := false
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { called = true; return nil }
	if _, _, _, err := engine.Apply(state, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: "own", Type: step.Command.Type, Payload: step.Command.Payload, AI: &work}, state.Rules, sources); err == nil || called {
		t.Fatal("missing pending birth clock certified zero", err, called)
	}
}
