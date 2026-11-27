package service

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestCapturedLockedCommandObservation(t *testing.T) {
	checkLockedCommandObservation(t, false, capturedRootAndDecision)
}

func TestLockedCommandObservation(t *testing.T) {
	for _, bound := range []bool{true, false} {
		name := "compatibility"
		if bound {
			name = "bound"
		}
		t.Run(name, func(t *testing.T) {
			checkLockedCommandObservation(t, bound, func(t *testing.T) (engine.State, engine.Sources, engine.LockedNativePlan) {
				root := nativeSliderFixture(t)
				root.AIControl.OrdinaryBodyHistoryVersion = engine.AIOrdinaryBodyObservationVersion
				root.AIControl.EvidenceVerificationVersion = engine.AIEvidenceVerificationVersion
				svc, _ := newMockService(t)
				var writer engine.LockedActorWriter
				actor := root.Phase.ActivePlayerOrder[root.Phase.ActivePlayerIndex]
				var plan engine.LockedNativePlan
				var err error
				if bound {
					plan, err = writer.DecideLockedNativeIntentWithBinding(context.Background(), batchowner.Locked(), nil, root, actor, svc.sources, ai.ChooseLockedNativeIntent, projectedNativePolicyForBinding)
				} else {
					plan, err = writer.DecideLockedNativeCommand(context.Background(), batchowner.Locked(), nil, root, actor, svc.sources, projectedNativePolicy)
				}
				if err != nil || plan.Command == nil || plan.Decision == nil {
					t.Fatal("missing slider plan", err)
				}
				return root, svc.sources, plan
			})
		})
	}
}

func checkLockedCommandObservation(t *testing.T, bound bool, setup func(*testing.T) (engine.State, engine.Sources, engine.LockedNativePlan)) {
	t.Helper()
	for _, mode := range []string{"accepted", "changed-fog", "stale", "context", "hook", "factory"} {
		t.Run(mode, func(t *testing.T) {
			root, sources, plan := setup(t)
			cmd := *plan.Command
			var ctx context.Context = context.Background()
			if mode == "context" {
				ctx = &controllerProjectionCallbackContext{Context: ctx}
			}
			var externalCalls, coldCalls int
			if mode == "factory" || mode == "hook" {
				// Compare the configured hook at the real execution boundary, not the
				// number of internal detached choices made before that boundary.
				policy := projectedNativePolicy(ctx, root)
				if mode == "factory" {
					factory := policy
					policy = func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
						externalCalls++
						return factory(actual, req)
					}
					sources = policy.Sources(sources)
				} else {
					sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { externalCalls++; return nil }
				}
				cold := sources
				if cold.VerifyAIEvidence == nil {
					cold.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
				}
				if _, _, _, err := engine.ApplyProjectedNativeCommand(ctx, root, cmd, root.Rules, cold, nil, policy); err != nil {
					t.Fatal(err)
				}
				coldCalls, externalCalls = externalCalls, 0
				if coldCalls == 0 {
					t.Fatalf("cold path did not invoke configured %s", mode)
				}
			}
			if mode == "changed-fog" {
				if root.Fog == nil {
					root.Fog = []engine.FogObservation{}
				} else {
					root.Fog = nil
				}
			}
			if mode == "stale" {
				cmd.AI.ExpectedSequence++
			}
			var pub engine.LockedParticipantPublication
			calls := 0
			obs := timedCommandObservation{meter: newCommandMeter(nil, CommandRequest{}), before: root, kind: cmd.Type, viewer: cmd.ActorPlayerID}
			observe := obs.lockedObserver()
			next, _, _, err := pub.ApplyLockedObserving(ctx, batchowner.Locked(), plan.Decision, root.Fog, cmd, root.Rules, sources, func(engine.AIEvidenceRequest) error { return nil }, func(i *engine.CommandObservationInspection) {
				calls++
				observe(i)
			})
			if coldCalls != externalCalls {
				t.Fatalf("configured %s calls=%d, cold=%d", mode, externalCalls, coldCalls)
			}
			if mode == "stale" {
				if err == nil || calls != 0 {
					t.Fatal(err, calls)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantCalls := 0
			if bound && (mode == "accepted" || mode == "changed-fog") {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Fatalf("finalized observations=%d, want %d", calls, wantCalls)
			}
			observed, projection, err := obs.finish(next)
			if err != nil {
				t.Fatal(err)
			}
			want, wire, err := visibility.CommandObservation(root, next, cmd.Type, cmd.ActorPlayerID)
			if err != nil || !reflect.DeepEqual(want, observed) || !bytes.Equal(wire, projection) {
				t.Fatal("observation changed", err)
			}
			wantJSON, err := engine.CanonicalStateJSON(want)
			if err != nil {
				t.Fatal(err)
			}
			gotJSON, err := engine.CanonicalStateJSON(observed)
			if err != nil || !bytes.Equal(wantJSON, gotJSON) {
				t.Fatal("canonical observed state changed", err)
			}
			next.Tiles[0].ID = ""
			if _, _, err := visibility.CommandObservation(root, next, cmd.Type, cmd.ActorPlayerID); err == nil {
				t.Fatal("returned graph carried validation")
			}
		})
	}
}

// A meter captures its clock at construction. Configuration must not be
// re-read after a source or even the clock itself has had a chance to run.
func TestCommandObservationAfterMeterClock(t *testing.T) {
	before := testState()
	after := testState()
	after.Fog = []engine.FogObservation{{}}
	var svc Service
	svc.now = func() time.Time {
		if svc.now == nil {
			after.Fog[0].MapOverlays = &engine.NativeMapOverlaySnapshot{}
		}
		svc.now = nil
		return time.Time{}
	}
	meter := newCommandMeter(svc.now, CommandRequest{})
	obs := timedCommandObservation{meter: meter, before: before, kind: engine.CommandNoop, viewer: "7"}
	if obs.lockedObserver() != nil {
		t.Fatal("captured injected clock entered the validated interval")
	}
	if _, _, err := obs.finish(after); err == nil || err.Error() != "updating gameplay visibility: invalid source map overlay snapshot" {
		t.Fatal("missed intervening clock mutation", err)
	}
}

func TestLockedCommandObservationRequiresOwner(t *testing.T) {
	if _, _, err := visibility.ObserveLockedCommand(batchowner.Owner{}, testState(), nil, engine.CommandNoop, "7"); !errors.Is(err, engine.ErrNativeSourceFrameUnavailable) {
		t.Fatal(err)
	}
}
