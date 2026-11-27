package service

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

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
