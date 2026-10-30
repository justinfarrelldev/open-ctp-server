package ai_test

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service"
)

func TestEarlyCadenceV2ActualPostgresHybridSameTurnDrainIsNotBodyOutcome(t *testing.T) {
	f := newEvidenceDatabase(t, "hybrid", func(s *engine.State) {
		for n := range s.Players {
			s.Players[n].Controller = engine.ControllerAI
		}
		s.Policy.Wars = []engine.TurnPolicyWar{{A: "account-7", B: "account-8"}}
	})
	ctx := context.Background()
	in := f.input(t)
	turn := in.Projection.Turn
	constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion})
	if err != nil {
		t.Fatal(err)
	}
	f.submit(t, issued.CommandID, issued.Command.Type, issued.Command.Payload, issued.Work)
	in = f.input(t)
	if in.Projection.OwnCommandQueue == nil || !in.Projection.OwnCommandQueue.Complete || len(in.Projection.OwnCommandQueue.CommandIDs) != 1 || in.Projection.OwnCommandQueue.CommandIDs[0] != issued.CommandID {
		t.Fatal("accepted body not actually queued")
	}
	fake := ai.EvidenceGatewayForgedTestWork(t, in, false)
	f.reject(t, "queued-is-not-success-v2", engine.CommandRoundComplete, nil, fake)
	f.submit(t, "actual-hybrid-close-a", engine.CommandRoundComplete, nil, nil)
	_, err = f.service.ExecuteAICommand(ctx, "account-8", service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, CommandID: "actual-hybrid-close-b", IdempotencyKey: "actual-hybrid-close-b", Type: engine.CommandRoundComplete, Payload: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	f.reload(t)
	in = f.input(t)
	if f.state.Policy.Stage != "conflict" || in.Projection.Turn != turn || in.Projection.OwnCommandQueue == nil || !in.Projection.OwnCommandQueue.Complete || len(in.Projection.OwnCommandQueue.CommandIDs) != 0 {
		t.Fatal("actual same-global-turn drain not observed")
	}
	waiting, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{})
	if err != nil || waiting.Command != nil || waiting.Done || waiting.Work != nil {
		t.Fatal("current queue absence fabricated successful callback", err)
	}
	wrongFailure := ai.EvidenceGatewayForgedTestWork(t, in, true)
	f.reject(t, "actual-success-not-rejected-v2", engine.CommandPass, nil, wrongFailure)
	proof := f.recover(t)
	if proof.Turn != turn || proof.Body == nil {
		t.Fatal("actual hybrid body turn changed")
	}
	next, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Outcomes: []ai.EarlyCadenceOutcome{proof}})
	if err != nil || next.Command == nil || next.Command.Type != engine.CommandSetPublicWorksRate {
		t.Fatal("actual current invocation proof did not advance", err)
	}
	f.submit(t, next.CommandID, next.Command.Type, next.Command.Payload, next.Work)
	saved, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
	if err != nil || saved.Reconciliation.Generation != 1 || saved.Reconciliation.LastArchive != nil || saved.Completed[0].Outcome.Turn != turn {
		t.Fatal("same-turn invocation expired/relabelled", err)
	}
}

func TestEarlyCadenceV2ActualPostgresRawOldCallbackCannotAdvanceInsteadOfExpiring(t *testing.T) {
	f := newEvidenceDatabase(t, "simultaneous", func(s *engine.State) {
		for n := range s.Players {
			s.Players[n].Controller = engine.ControllerAI
		}
	})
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
	// The normalized actual old body really exists at this parent/turn. It may
	// settle an EXPIRED reference, never advance the expired invocation itself.
	in = f.input(t)
	bad := ai.EvidenceGatewayForgedTestWork(t, in, false)
	f.reject(t, "old-callback-must-expire-v2", engine.CommandSetWar, []byte(`{"target_player_id":"account-8","at_war":true}`), bad)
}
