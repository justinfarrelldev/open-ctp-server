package ai_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
)

func TestEarlyCadenceV2ActualPostgresBoundedRotationUnknownConservationAndNoResurrection(t *testing.T) {
	f := newV2ManagementDatabase(t, "sequential")
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	var firstToken string
	var firstReference ai.EarlyCadenceReference
	unknown := uint64(0)
	for n := 0; n < 8; n++ {
		in = f.input(t)
		facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		request := ai.EarlyCadenceRequest{Facts: &facts}
		if n == 0 {
			request.Constructor = &constructor
			request.ReconciliationVersion = ai.EarlyCadenceReconciliationVersion
		}
		// Withhold historical outcomes: even actual current scalar values cannot
		// turn the prior pending body into a claimed successful callback.
		next, err := ai.PlanEarlyCadence(ctx, in, f.program, request)
		if err != nil || next.Work == nil {
			t.Fatal("rotation blocked", n, err)
		}
		if next.Command != nil {
			f.submit(t, next.CommandID, next.Command.Type, next.Command.Payload, next.Work)
		} else {
			if !next.Done {
				t.Fatal("incomplete source facts", next)
			}
			f.submit(t, fmt.Sprintf("real-final-pass-%d", n), engine.CommandPass, nil, next.Work)
		}
		saved, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
		if err != nil {
			t.Fatal(err)
		}
		if saved.Reconciliation.Generation != uint64(n+1) || saved.Reconciliation.HighWater != uint64(n) || saved.Reconciliation.UnknownCount < unknown || len(saved.Reconciliation.Outstanding) != 0 {
			t.Fatal("generation/unknown accounting changed")
		}
		unknown = saved.Reconciliation.UnknownCount
		if n == 0 {
			firstToken = saved.Pending.CommandID
			firstReference = ai.EarlyCadenceReference{Identity: saved.Identity, Generation: 1, Turn: saved.Turn, StartRevision: saved.StartRevision, StartSequence: saved.StartSequence, Pending: *saved.Pending}
		}
		if n > 0 && (saved.Reconciliation.LastArchive.Generation != uint64(n) || saved.Reconciliation.LastArchive.Invocation.Reconciliation != nil) {
			t.Fatal("archive recursively retained history")
		}
		var bytes int
		if err := f.db.Get(&bytes, `SELECT octet_length(canonical_state_json->'ai_control'->'players'->0->>'data') FROM world_turn_states WHERE game_id=44`); err != nil {
			t.Fatal(err)
		}
		if bytes > 128<<10 {
			t.Fatal("bounded trace grew with rounds", bytes)
		}
		if next.Command != nil {
			closeEvidenceRound(t, f)
		} else { // A's real final pass already handed off to B.
			id := fmt.Sprintf("real-other-final-pass-%d", n)
			_, err := f.service.ExecuteAICommand(ctx, "account-8", service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, CommandID: id, IdempotencyKey: id, Type: engine.CommandPass, Payload: []byte(`{}`)})
			if err != nil {
				t.Fatal(err)
			}
			f.reload(t)
		}
		rejectEarlyTokenReuse(t, f, firstToken, fmt.Sprintf("new-key-after-rotation-%d", n))
	}
	in = f.input(t)
	if _, err := ai.BeginEarlyCadenceReferenceRecovery(ctx, in, firstReference); err == nil {
		t.Fatal("compacted unknown token recovered as outstanding")
	}
	facts, err := ai.EarlyCadenceHistoryTestFacts(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	next, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Facts: &facts})
	if err != nil {
		t.Fatal(err)
	}
	bad := ai.EvidenceGatewayMutateTestWork(t, next.Work, func(m *ai.StrategicCheckpoint) {
		m.Reconciliation.Outstanding = append(m.Reconciliation.Outstanding, firstReference)
	})
	f.reject(t, "raw-compacted-reference-resurrection", engine.CommandSetWar, []byte(`{"target_player_id":"account-8","at_war":true}`), bad)
}

func TestEarlyCadenceV2ActualPostgresOlderReferenceRecoveryAuthenticatesBothOldAndCurrentParents(t *testing.T) {
	f := newV2ManagementDatabase(t, "sequential")
	ctx := context.Background()
	in := f.input(t)
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	first, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion})
	if err != nil {
		t.Fatal(err)
	}
	f.submit(t, first.CommandID, first.Command.Type, first.Command.Payload, first.Work)
	closeEvidenceRound(t, f)
	in = f.input(t)
	in.Projection.OwnCommandQueue = nil
	second, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	f.submit(t, second.CommandID, second.Command.Type, second.Command.Payload, second.Work)
	in = f.input(t)
	before, err := ai.StrategicCheckpointFromWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	ref := before.Reconciliation.Outstanding[0]
	scan, err := ai.BeginEarlyCadenceReferenceRecovery(ctx, in, ref)
	if err != nil {
		t.Fatal(err)
	}
	for !scan.Complete() {
		next, err := ai.ReadEarlyCadenceBodyRecovery(ctx, in, *scan, f.gateway, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		scan = &next
	}
	old := scan.Outcome()
	if old == nil || old.CommandID != first.CommandID {
		t.Fatal("actual older body not recovered")
	}
	current := f.recover(t)
	third, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Outcomes: []ai.EarlyCadenceOutcome{*old, current}})
	if err != nil || third.Command == nil || third.Command.Type != engine.CommandSetScienceRate {
		t.Fatal("two actual proof parents did not progress", third, err)
	}
	for _, kind := range []string{"archive-mutation", "settled-old-clock", "new-birth-old-token", "completion-clock"} {
		bad := ai.EvidenceGatewayMutateTestWork(t, third.Work, func(m *ai.StrategicCheckpoint) {
			switch kind {
			case "archive-mutation":
				m.Reconciliation.LastArchive.Invocation.Previous.PersonalityID = "rebound"
			case "settled-old-clock":
				m.Reconciliation.Settled[0].Outcome.Sequence = current.Sequence
			case "new-birth-old-token":
				m.Pending.CommandID = first.CommandID
			case "completion-clock":
				m.Completed[len(m.Completed)-1].Revision = 0
				m.Completed[len(m.Completed)-1].Sequence = 0
			}
		})
		f.reject(t, third.CommandID, third.Command.Type, third.Command.Payload, bad)
	}
	f.submit(t, third.CommandID, third.Command.Type, third.Command.Payload, third.Work)
	saved, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
	if err != nil || len(saved.Reconciliation.Outstanding) != 0 || saved.Reconciliation.Settled[0].Outcome.CommandID != first.CommandID || !reflect.DeepEqual(saved.Reconciliation.LastArchive, before.Reconciliation.LastArchive) {
		t.Fatal("old reference/immutable archive was rebound", err)
	}
}
