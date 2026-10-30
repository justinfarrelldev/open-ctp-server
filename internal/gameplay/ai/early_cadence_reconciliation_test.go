package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// Actual ordinary rollover, not a guessed turn increment. The old government
// body ran; its history may be unavailable. Expiry must never run old Next or
// readiness, infer its result from current government, or rebind its token.
func TestEarlyCadenceV2ExpiresPendingWithoutFabricatingOldCompletion(t *testing.T) {
	for _, retire := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing-queue-stays-unknown", true: "complete-absence-retires-unknown"}[retire], func(t *testing.T) {
			ctx := context.Background()
			s, program := earlyCadenceFixture(t)
			in := ownedRallyPassInput(t, s)
			constructor, err := BindEarlyCadenceConstructor(ctx, in, program, "LEADER")
			if err != nil {
				t.Fatal(err)
			}
			step, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{Constructor: &constructor, ReconciliationVersion: EarlyCadenceReconciliationVersion})
			if err != nil {
				t.Fatal(err)
			}
			s, _, _, err = engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: step.CommandID, ActorPlayerID: in.Projection.ViewerPlayerID, Type: step.Command.Type, Payload: step.Command.Payload, AI: step.Work}, s.Rules, earlyCadenceSources())
			if err != nil {
				t.Fatal(err)
			}
			old, err := StrategicCheckpointFromWork(ctx, ownedRallyPassInput(t, s))
			if err != nil {
				t.Fatal(err)
			}
			turn := s.Phase.Turn
			for s.Phase.Turn == turn {
				actor := s.Phase.ActivePlayerOrder[s.Phase.ActivePlayerIndex]
				s, _, _, err = engine.Apply(s, engine.Command{SchemaVersion: engine.CommandSchemaV1, ID: "actual-close-" + actor, ActorPlayerID: actor, Type: engine.CommandPass, Payload: []byte(`{}`)}, s.Rules, earlyCadenceSources())
				if err != nil {
					t.Fatal(err)
				}
			}
			s = earlyCadenceRestart(t, s)
			in = ownedRallyPassInput(t, s)
			if retire {
				in.Projection.OwnCommandQueue = &engine.OwnCommandQueueObservation{Version: engine.OwnCommandQueueVersion, GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, Revision: in.Projection.Revision, Sequence: in.EventSequence, Turn: in.Projection.Turn, Complete: true, CommandIDs: []string{}}
			}
			next, err := PlanEarlyCadence(ctx, in, program, EarlyCadenceRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if next.Command == nil || next.Command.Type != engine.CommandSetPublicWorksRate {
				t.Fatal("unrelated current PW phase did not progress", next)
			}
			projected := in
			projected.Work = &next.Work.Next
			m, err := StrategicCheckpointFromWork(ctx, projected)
			if err != nil {
				t.Fatal(err)
			}
			if m.Schema != EarlyCadenceVersionV2 || m.Reconciliation.Generation != 2 || m.Reconciliation.HighWater != 1 || m.Reconciliation.LastArchive.Disposition != "EXPIRED" || !reflect.DeepEqual(m.Reconciliation.LastArchive.Invocation.Pending, old.Pending) || !reflect.DeepEqual(m.Previous, old.Current) || !reflect.DeepEqual(m.Current, old.Current) {
				t.Fatal("expiry rebound or replayed old invocation")
			}
			if len(m.Reconciliation.LastArchive.Invocation.Completed) != len(old.Completed) || m.Reconciliation.LastArchive.Invocation.Phase != old.Phase || m.Reconciliation.LastArchive.Invocation.Turn != old.Turn {
				t.Fatal("old callback prefix/turn changed")
			}
			if retire {
				if len(m.Reconciliation.Outstanding) != 0 || len(m.Reconciliation.Settled) != 1 || m.Reconciliation.Settled[0].Disposition != "UNKNOWN" || m.Reconciliation.Settled[0].Outcome != nil || m.Reconciliation.UnknownCount != 1 {
					t.Fatal("absence fabricated receipt/discarded unknown")
				}
			} else if len(m.Reconciliation.Outstanding) != 1 || m.Reconciliation.UnknownCount != 0 {
				t.Fatal("missing snapshot treated as absent")
			}
			if len(m.Completed) != 1 || m.Completed[0].Outcome != nil || m.Pending.CommandID == old.Pending.CommandID || m.Pending.Turn != in.Projection.Turn {
				t.Fatal("new callback credited/reused old command")
			}
		})
	}
}
