package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestEarlyCadenceV2NeverMigratesSavedV1OrAcceptsUnavailableQueue(t *testing.T) {
	ctx := context.Background()
	s, program := earlyCadenceFixture(t)
	in := ownedRallyPassInput(t, s)
	constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	v1, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor})
	if err != nil {
		t.Fatal(err)
	}
	saved := in
	saved.Work = &v1.Work.Next
	if _, err := PlanEarlyCadence(ctx, saved, program, EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: EarlyCadenceReconciliationVersion}); err == nil {
		t.Fatal("saved v1 upgraded")
	}
	legacy, err := StrategicCheckpointFromWork(ctx, saved)
	if err != nil {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(legacy)
	if bytes.Contains(wire, []byte("reconciliation")) || legacy.Schema != EarlyCadenceVersion {
		t.Fatal("v1 wire gained v2 fields")
	}
	if _, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: "future"}); err == nil {
		t.Fatal("future selector accepted")
	}
	initial, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: EarlyCadenceReconciliationVersion})
	if err != nil {
		t.Fatal(err)
	}
	s, _, _, err = engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: initial.CommandID, ActorPlayerID: in.Projection.ViewerPlayerID, Type: initial.Command.Type, Payload: initial.Command.Payload, AI: initial.Work}, s.Rules, earlyCadenceSources())
	if err != nil {
		t.Fatal(err)
	}
	s = reconciliationCloseUnitRound(t, s)
	for _, kind := range []string{"version", "actor", "game", "rules", "catalog", "revision", "sequence", "turn", "partial", "nil-ids", "oversized", "unsorted", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			input := reconciliationKnownEmptyQueue(ownedRallyPassInput(t, s))
			q := input.Projection.OwnCommandQueue
			switch kind {
			case "version":
				q.Version = "future"
			case "actor":
				q.PlayerID = "foreign"
			case "game":
				q.GameID++
			case "rules":
				q.RulesHash = strings.Repeat("b", 64)
			case "catalog":
				q.CatalogHash = strings.Repeat("b", 64)
			case "revision":
				q.Revision--
			case "sequence":
				q.Sequence--
			case "turn":
				q.Turn--
			case "partial":
				q.Complete = false
			case "nil-ids":
				q.CommandIDs = nil
			case "oversized":
				q.CommandIDs = []string{strings.Repeat("x", engine.MaxOwnCommandQueueBytes)}
			case "unsorted":
				q.CommandIDs = []string{"z", "a"}
			case "duplicate":
				q.CommandIDs = []string{"same", "same"}
			}
			step, err := PlanEarlyCadence(ctx, input, program, EarlyCadenceRequest{})
			if err != nil {
				t.Fatal(err)
			}
			projected := input
			projected.Work = &step.Work.Next
			m, err := StrategicCheckpointFromWork(ctx, projected)
			if err != nil || len(m.Reconciliation.Outstanding) != 1 || len(m.Reconciliation.Settled) != 0 || m.Reconciliation.UnknownCount != 0 {
				t.Fatal("unavailable snapshot treated as known absence", err)
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := PlanEarlyCadence(canceled, ownedRallyPassInput(t, s), program, EarlyCadenceRequest{}); err == nil {
		t.Fatal("cancellation ignored")
	}
	if _, err := PlanEarlyCadence(ctx, ownedRallyPassInput(t, s), program, EarlyCadenceRequest{Outcomes: make([]EarlyCadenceOutcome, MaxEarlyCadenceOutcomes+1)}); err == nil {
		t.Fatal("oversized proof page accepted")
	}
}
func TestEarlyCadenceV2PreservesSelectionReadinessYieldsAtOneOriginalCAS(t *testing.T) {
	ctx := context.Background()
	state, program := earlyCadenceFixture(t)
	state, _, outcome := runEarlyCadenceBodies(t, state, program, true, engine.CommandSetResearch, EarlyCadenceReconciliationVersion)
	in := ownedRallyPassInput(t, state)
	first, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Outcomes: []EarlyCadenceOutcome{*outcome}, YieldBefore: EarlyCadenceSelection})
	if err != nil || first.Yielded != EarlyCadenceSelection || first.Command != nil {
		t.Fatal("selection handoff lost", err)
	}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err = batch.Append(ctx, first.Work); err != nil {
		t.Fatal(err)
	}
	facts := strategicPolicyFacts()
	facts.Round = int64(in.Projection.Turn)
	bound, err := BindEarlyCadenceFacts(ctx, batch.Input(), facts)
	if err != nil {
		t.Fatal(err)
	}
	second, err := PlanEarlyCadence(ctx, batch.Input(), program, EarlyCadenceRequest{Facts: &bound, YieldBefore: EarlyCadenceReadiness})
	if err != nil || second.Yielded != EarlyCadenceReadiness || second.Command != nil {
		t.Fatal("readiness handoff lost", err)
	}
	if err = batch.Append(ctx, second.Work); err != nil {
		t.Fatal(err)
	}
	m, err := StrategicCheckpointFromWork(ctx, batch.Input())
	if err != nil || m.Schema != EarlyCadenceVersionV2 || m.Pending != nil || m.Phase != EarlyCadenceReadiness {
		t.Fatal("premature readiness/new version lost", err)
	}
	work, err := batch.Checkpoint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if work.ExpectedSequence != in.Work.Sequence || work.ExpectedHash != in.Work.ContentHash {
		t.Fatal("handoffs rebased original CAS")
	}
}
