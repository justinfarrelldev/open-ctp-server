package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Test-only export uses the real compiled source-cadence fixture without an
// ai->service production dependency. Strict policy is selected at actual turn1.
func EvidenceGatewayTestFixture(t *testing.T) (engine.State, *rules.OriginalAIProgram, engine.Sources) {
	t.Helper()
	state, program, sources := EarlyCadenceHistoryTestFixture(t)
	state.Phase.Turn = 1
	var err error
	state, err = engine.InitializeAIEvidenceVerification(state)
	if err != nil {
		t.Fatal(err)
	}
	// Source scenario76 is an explicit fixture boundary, not a claim to have
	// simulated native constructor interleaving or all75 preceding turns.
	state.Phase.Turn = 76
	return state, program, sources
}
func EvidenceGatewayV2TokenTestOnly(in ControllerInput, constructor EarlyCadenceConstructor, generation uint64, phase EarlyCadencePhase) string {
	memory := StrategicCheckpoint{Schema: EarlyCadenceVersionV2, Identity: in.Identity(), Constructor: constructor, Turn: constructor.Turn, Reconciliation: &EarlyCadenceReconciliation{Version: EarlyCadenceReconciliationVersion, Generation: generation}}
	return earlyCadenceCommandTokenForPhase(memory, phase)
}

func EvidenceGatewayForgedTestWork(t *testing.T, in ControllerInput, rejected bool) *engine.AIWorkTransition {
	t.Helper()
	memory, err := StrategicCheckpointFromWork(context.Background(), in)
	if err != nil || memory == nil || memory.Pending == nil {
		t.Fatal("missing pending", err)
	}
	p := memory.Pending
	out := EarlyCadenceOutcome{Schema: EarlyCadenceOutcomeVersion, Identity: in.Identity(), CommandID: p.CommandID, CommandType: p.Command.Type, Revision: in.Projection.Revision, Sequence: in.EventSequence, Turn: in.Projection.Turn}
	if rejected {
		out.Rejection = &RejectionHistoryEntry{Revision: out.Revision, Sequence: out.Sequence, Observation: engine.AIRejectionObservation{PlayerID: in.Projection.ViewerPlayerID, CommandType: p.Command.Type, CommandPayload: p.Command.Payload, Notification: engine.Notification{ID: "order-rejected:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", PlayerID: in.Projection.ViewerPlayerID, Kind: "order.rejected", Turn: out.Turn, CommandID: out.CommandID}}}
	} else {
		out.Body = &EarlyCadenceBodyProof{EventType: engine.OrdinaryBodyEventType(p.Command.Type), Payload: p.Command.Payload}
	}
	memory.Completed = append(memory.Completed, earlyCadenceCompletion{Phase: p.Phase, Revision: out.Revision, Sequence: out.Sequence, Pending: p, Outcome: &out})
	memory.Pending = nil
	memory.Phase = earlyCadencePhases[len(memory.Completed)]
	draft := rawEarlyCadenceCheckpoint(t, in, memory)
	return &engine.AIWorkTransition{ExpectedSequence: in.Work.Sequence, ExpectedHash: in.Work.ContentHash, Next: *draft.Work}
}
func EvidenceGatewayMutateTestWork(t *testing.T, work *engine.AIWorkTransition, mutate func(*StrategicCheckpoint)) *engine.AIWorkTransition {
	t.Helper()
	var root map[string]json.RawMessage
	if err := json.Unmarshal(work.Next.Data, &root); err != nil {
		t.Fatal(err)
	}
	var envelope controllerComponentEnvelope
	if err := json.Unmarshal(root[strategicCheckpointWorkKey], &envelope); err != nil {
		t.Fatal(err)
	}
	var memory StrategicCheckpoint
	if err := json.Unmarshal(envelope.Data, &memory); err != nil {
		t.Fatal(err)
	}
	identity := memory.Identity
	mutate(&memory)
	in := ControllerInput{GameID: identity.GameID, Version: engine.AIControllerVersion, RulesHash: identity.RulesHash, CatalogHash: identity.AIHash, EventSequence: memory.StartSequence}
	in.Projection.ViewerPlayerID = identity.PlayerID
	in.Projection.Turn = work.Next.Turn
	// Raw component writer only; this intentionally does not invoke semantic
	// validation, as the final ordinary gateway must reject bad private drafts.
	data, _ := json.Marshal(memory)
	hash := sha256.Sum256(data)
	sum := hex.EncodeToString(hash[:])
	updated, err := prepareControllerComponentWork(in, root, strategicCheckpointWorkKey, data, sum)
	if err != nil {
		t.Fatal(err)
	}
	updated.ExpectedSequence = work.ExpectedSequence
	updated.ExpectedHash = work.ExpectedHash
	updated.Next, err = engine.NewAIPlayerWork(work.Next.PlayerID, work.Next.Turn, work.Next.Sequence, updated.Next.Data)
	if err != nil {
		t.Fatal(err)
	}
	return updated
}
