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

func closeEvidenceRound(t *testing.T, f *evidenceDatabase) {
	t.Helper()
	turn := f.state.Phase.Turn
	for n := 0; f.state.Phase.Turn == turn && n < 8; n++ {
		actor := f.state.Phase.ActivePlayerOrder[f.state.Phase.ActivePlayerIndex]
		kind := engine.CommandPass
		if (f.state.Phase.Mode == "simultaneous" || f.state.Phase.Mode == "hybrid") && f.state.Policy.Stage != "conflict" {
			kind = engine.CommandRoundComplete
			for _, player := range f.state.Players {
				closed := false
				for _, id := range f.state.Policy.EarlyEnds {
					closed = closed || id == player.ID
				}
				if !closed {
					actor = player.ID
					break
				}
			}
		}
		id := fmt.Sprintf("actual-close-%d-%s", f.state.Revision, actor)
		_, err := f.service.ExecuteAICommand(context.Background(), actor, service.CommandRequest{GameID: 44, ExpectedRevision: f.state.Revision, IdempotencyKey: id, CommandID: id, Type: kind, Payload: []byte(`{}`)})
		if err != nil {
			t.Fatal(err)
		}
		f.reload(t)
	}
	if f.state.Phase.Turn <= turn {
		t.Fatal("ordinary round did not advance")
	}
}

func TestEarlyCadenceV2ActualPostgresExpiryAuthenticatesOldProofOrRetiresOnlyUnknown(t *testing.T) {
	for _, mode := range []string{"sequential", "long_turn", "simultaneous", "hybrid"} {
		for _, actualProof := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/proof-%v", mode, actualProof), func(t *testing.T) {
				f := newEvidenceDatabase(t, mode, func(s *engine.State) {
					for n := range s.Players {
						s.Players[n].Controller = engine.ControllerAI
					}
					if mode == "hybrid" {
						s.Policy.Wars = []engine.TurnPolicyWar{{A: "account-7", B: "account-8"}}
					}
				})
				ctx := context.Background()
				in := f.input(t)
				constructor, err := ai.BindEarlyCadenceConstructor(ctx, in, f.program, "LEADER")
				if err != nil {
					t.Fatal(err)
				}
				issued, err := ai.PlanEarlyCadence(ctx, in, f.program, ai.EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: ai.EarlyCadenceReconciliationVersion})
				if err != nil {
					t.Fatal(err)
				}
				f.submit(t, issued.CommandID, issued.Command.Type, issued.Command.Payload, issued.Work)
				before, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
				if err != nil {
					t.Fatal(err)
				}
				closeEvidenceRound(t, f)
				proof := f.recover(t)
				request := ai.EarlyCadenceRequest{}
				if actualProof {
					request.Outcomes = []ai.EarlyCadenceOutcome{proof}
				}
				step, err := ai.PlanEarlyCadence(ctx, f.input(t), f.program, request)
				if err != nil || step.Command == nil || step.Command.Type != engine.CommandSetPublicWorksRate {
					t.Fatal("new invocation cannot progress", err)
				}
				for _, mutation := range []string{"archive-pending", "archive-strategy", "generation", "discard", "unknown-credit", "actual-forgery"} {
					t.Run(mutation, func(t *testing.T) {
						bad := ai.EvidenceGatewayMutateTestWork(t, step.Work, func(m *ai.StrategicCheckpoint) {
							switch mutation {
							case "archive-pending":
								m.Reconciliation.LastArchive.Invocation.Pending.CommandID = "replacement"
							case "archive-strategy":
								m.Reconciliation.LastArchive.Invocation.Current.PersonalityID = "replacement"
							case "generation":
								m.Reconciliation.Generation++
							case "discard":
								m.Reconciliation.Settled = nil
							case "unknown-credit":
								m.Reconciliation.UnknownCount++
							case "actual-forgery":
								fake := proof
								fake.Sequence = 2
								fake.Revision = 2
								fake.Turn = before.Turn
								m.Reconciliation.Settled[0].Disposition = "SUCCEEDED"
								m.Reconciliation.Settled[0].Outcome = &fake
								if !actualProof {
									m.Reconciliation.UnknownCount = 0
								}
							}
						})
						f.reject(t, step.CommandID, step.Command.Type, step.Command.Payload, bad)
					})
				}
				calls := f.state.RetailRNG.Calls
				f.submit(t, step.CommandID, step.Command.Type, step.Command.Payload, step.Work)
				saved, err := ai.StrategicCheckpointFromWork(ctx, f.input(t))
				if err != nil || saved.Reconciliation.Generation != 2 || saved.Reconciliation.LastArchive.Disposition != "EXPIRED" || !reflect.DeepEqual(saved.Reconciliation.LastArchive.Invocation.Pending, before.Pending) || !reflect.DeepEqual(saved.Previous, before.Current) || f.state.RetailRNG.Calls != calls {
					t.Fatal("archive/body transaction changed actual chronology", err)
				}
				settled := saved.Reconciliation.Settled[0]
				if actualProof {
					if settled.Outcome == nil || settled.Outcome.Turn != proof.Turn || settled.Disposition != "SUCCEEDED" {
						t.Fatal("actual old effect turn relabelled")
					}
				} else if settled.Outcome != nil || settled.Disposition != "UNKNOWN" || saved.Reconciliation.UnknownCount != 1 {
					t.Fatal("queue absence became claimed body success")
				}
				f.reject(t, step.CommandID+"-stale", step.Command.Type, step.Command.Payload, step.Work)
			})
		}
	}
}
