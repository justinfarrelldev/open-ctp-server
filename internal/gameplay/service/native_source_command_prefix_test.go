package service

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// The actual execution factory deliberately differs from the planner. Its
// first observation and rejection must be identical to a cold replay, even
// when the committed and visibility-upgraded fog differ from the planner's.
func TestCapturedCommandPrefixUsesActualPolicyAfterCAS(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("requires rev97 established-ai capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if state.Revision != 97 {
		t.Skip("requires rev97 established-ai capture")
	}
	actor := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
	ctx := context.Background()
	svc, _ := newMockService(t)
	sources := nativeParticipantSources(ctx, state, svc.sources)
	_, cmd, err := engine.PrepareNativeParticipantSource(ctx, state, actor, sources)
	if err != nil {
		t.Fatal(err)
	}
	_, prefix, err := engine.PrepareBatchNativeParticipantSource(ctx, state, actor, sources)
	if err != nil || prefix == nil {
		t.Fatal("missing player-begin prefix", err)
	}
	rejection := errors.New("locked chooser rejected the first country policy")
	for _, mode := range []string{"exact", "visibility-upgrade", "stale-cas"} {
		t.Run(mode, func(t *testing.T) {
			root, err := engine.CloneCanonicalState(state)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "visibility-upgrade" {
				root.Fog = nil
				root, err = visibility.Update(root)
				if err != nil || reflect.DeepEqual(root.Fog, state.Fog) {
					t.Fatal("test requires changed fog", err)
				}
			}
			submission := *cmd
			if mode == "stale-cas" {
				work := *cmd.AI
				work.ExpectedSequence++
				submission.AI = &work
			}
			var firstState engine.State
			var firstQueueCap int
			var firstErr string
			for i, p := range []*engine.NativeCommandPrefix{nil, prefix, prefix} {
				calls := 0
				locked := svc.sources
				locked.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
				locked.PrepareNativePolicyResult = func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
					calls++
					if req.IsNativeSourceReadPlan() || req.Command.ID != cmd.ID || req.SourceCallback.Callback != engine.NativeSourceCallbackGovernment {
						t.Fatal("wrong execution boundary")
					}
					if i == 0 {
						firstState = actual
						turn := *actual.NativeSourceTurn
						events := *turn.Events
						current := *events.Current
						events.Current, turn.Events, firstState.NativeSourceTurn = &current, &events, &turn
						firstQueueCap = cap(actual.NativeSourceTurn.Events.Queue)
					} else if n := cap(actual.NativeSourceTurn.Events.Queue); n != firstQueueCap {
						t.Fatalf("unrestricted factory observed queue capacity %d instead of %d", n, firstQueueCap)
					} else if !reflect.DeepEqual(firstState, actual) {
						t.Fatal("prefix changed first locked observation")
					}
					// A rejecting factory owns no part of the locked input. Mutate a
					// nested branch after observing it; retry uses the same handle.
					actual.NativeSourceTurn.Events.Current.CallbackOrdinal++
					return nil, rejection
				}
				_, _, _, err := engine.ApplyProjectedNativeCommand(ctx, root, submission, root.Rules, locked, p, nil)
				if err == nil {
					t.Fatal("unexpected publication")
				}
				if mode == "stale-cas" {
					if calls != 0 {
						t.Fatal("factory ran before CAS")
					}
				} else if calls != 1 || !errors.Is(err, rejection) {
					t.Fatal("lost locked policy rejection", calls, err)
				}
				if i == 0 {
					firstErr = err.Error()
				} else if firstErr != err.Error() {
					t.Fatal("different first error", firstErr, err)
				}
			}
		})
	}
}

// Start at the retained rev97 game, not a manufactured MatchResources frame.
// The first two ordinary policy bodies establish the input to the long run.
func TestCapturedCommandPrefixMatchingChooser(t *testing.T) {
	path := os.Getenv("CTP_NATIVE_BATCH_CAPTURE")
	if path == "" {
		t.Skip("requires rev97 established-ai capture")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state, err := engine.DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if state.Revision != 97 {
		t.Skip("requires rev97 established-ai capture")
	}
	ctx := context.Background()
	svc, _ := newMockService(t)
	actor := state.Phase.ActivePlayerOrder[state.Phase.ActivePlayerIndex]
	sources := svc.sources
	sources.VerifyAIEvidence = func(engine.AIEvidenceRequest) error { return nil }
	for revision := 97; revision < 99; revision++ {
		_, cmd, err := engine.PrepareNativeParticipantSource(ctx, state, actor, nativeParticipantSources(ctx, state, sources))
		if err != nil || cmd == nil || cmd.Type != engine.CommandSetSocialPolicy {
			t.Fatal("missing opening economic policy", err)
		}
		state, err = visibility.Update(state)
		if err != nil {
			t.Fatal(err)
		}
		next, _, _, err := engine.ApplyProjectedNativeCommand(ctx, state, *cmd, state.Rules, sources, nil, projectedNativePolicy(ctx, state))
		if err != nil {
			t.Fatal(err)
		}
		state, err = visibility.UpdateAfterCommand(state, next, cmd.Type)
		if err != nil || state.Revision != int64(revision+1) {
			t.Fatal("opening policy revision", state.Revision, err)
		}
	}
	planning := nativeParticipantSources(ctx, state, sources)
	_, cmd, err := engine.PrepareNativeParticipantSource(ctx, state, actor, planning)
	if err != nil || cmd == nil || cmd.Type != engine.CommandMoveUnit {
		t.Fatal("expected matching move", err)
	}
	_, prefix, err := engine.PrepareBatchNativeParticipantSource(ctx, state, actor, planning)
	if err != nil || prefix == nil {
		t.Fatal("missing matching prefix", err)
	}
	t.Run("accept", func(t *testing.T) {
		var coldState engine.State
		var coldEvents []engine.Event
		var coldResult engine.Result
		for _, hint := range []*engine.NativeCommandPrefix{nil, prefix} {
			locked := sources
			locked.IDs = &fixedIDs{}
			calls := 0
			policy := projectedNativePolicy(ctx, state)
			chooser := func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
				calls++
				if req.IsNativeSourceReadPlan() || req.SourceCallback == nil || req.SourceCallback.Callback != engine.NativeSourceCallbackMatchResources || !reflect.DeepEqual(req.Command, *cmd) {
					t.Fatal("expected original matching submission at locked chooser")
				}
				partial, ok := matchingTaskFactoryInput(ctx, actual, req)
				if !ok || partial.NativeMatchingTask == nil || len(partial.Projection.Tiles) != 0 || len(partial.Projection.Units) != 1 || partial.Projection.Units[0].ID != partial.NativeMatchingTask.UnitID {
					t.Fatal("missing owner-only matching input")
				}
				if _, ok := matchingTaskFactoryInput(struct{ context.Context }{ctx}, actual, req); ok {
					t.Fatal("shortened borrowed read")
				}
				full, err := nativeSourceInputFromSnapshot(ctx, actual, req.GameID, req.Cursor.PlayerID, req.SourceCallback)
				if err != nil {
					t.Fatal(err)
				}
				want, err := ai.PlanNativeParticipantFactoryResult(ctx, full, full.NativeProgram, req)
				if err != nil {
					t.Fatal(err)
				}
				got, err := ai.PlanNativeParticipantFactoryResult(ctx, partial, partial.NativeProgram, req)
				if err != nil || !reflect.DeepEqual(want, got) {
					t.Fatal("narrow matching decision differs", err)
				}
				return policy(actual, req)
			}
			next, events, result, err := engine.ApplyProjectedNativeCommand(ctx, state, *cmd, state.Rules, locked, hint, chooser)
			if err != nil || calls != 1 || len(events) == 0 || result.CommandID != cmd.ID || next.Revision != state.Revision+1 {
				t.Fatalf("matching submission: calls=%d events=%d result=%+v err=%v", calls, len(events), result, err)
			}
			if hint == nil {
				coldState, coldEvents, coldResult = next, events, result
				continue
			}
			if !reflect.DeepEqual(result, coldResult) {
				t.Error("matching resume changed command result")
			}
			if !reflect.DeepEqual(events, coldEvents) {
				t.Error("matching resume changed ordered events")
			}
			if !reflect.DeepEqual(next, coldState) {
				t.Error("matching resume changed final state")
			}
		}
	})
	for _, mode := range []string{"exact", "changed-fog", "borrowed", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			root := state
			var poll context.Context = ctx
			switch mode {
			case "changed-fog":
				root.Fog = nil
				root, err = visibility.Update(root)
				if err != nil || reflect.DeepEqual(root.Fog, state.Fog) {
					t.Fatal("expected different fog", err)
				}
			case "borrowed":
				var cancel context.CancelFunc
				poll, cancel = context.WithCancel(ctx)
				defer cancel()
			case "canceled":
				var cancel context.CancelFunc
				poll, cancel = context.WithCancel(ctx)
				cancel()
			}
			var first engine.State
			for _, hint := range []*engine.NativeCommandPrefix{nil, prefix, prefix} {
				calls := 0
				chooser := func(actual engine.State, req engine.NativeParticipantProgressRequest) (*engine.NativePolicyFactoryResult, error) {
					calls++
					if req.SourceCallback.Callback != engine.NativeSourceCallbackMatchResources || req.IsNativeSourceReadPlan() {
						t.Fatal("wrong matching boundary")
					}
					if hint == nil {
						first, err = engine.CloneCanonicalState(actual)
						if err != nil {
							t.Fatal(err)
						}
					} else if !reflect.DeepEqual(first, actual) {
						t.Fatal("locked matching world differs from cold")
					}
					// A rejecting chooser may write the projected graph. The next
					// attempt with the same hint must see the original tile.
					actual.Tiles[0].Pollution++
					// A different policy wins under lock. The planner cannot authorize its move.
					return engine.NewNativePolicyDecision(req, engine.NativeParticipantPolicyProposeBody, &engine.NativeParticipantPolicyBody{Type: cmd.Type, Payload: cmd.Payload, CommandID: "different-locked-body", Work: cmd.AI})
				}
				_, _, _, err := engine.ApplyProjectedNativeCommand(poll, root, *cmd, root.Rules, sources, hint, chooser)
				if mode == "canceled" {
					if calls != 0 || !errors.Is(err, context.Canceled) {
						t.Fatal(calls, err)
					}
					continue
				}
				if calls != 1 || err == nil || !strings.Contains(err.Error(), "actual source body differs from original submission") {
					t.Fatal(calls, err)
				}
			}
		})
	}
}
