package engine

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func motivationRunCapture(t testing.TB) *nativeSourceResolutionSession {
	t.Helper()
	dir := os.Getenv("CTP_POLICY_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires captured ComputeMotivations frontier")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "compute-motivations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	return &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: state.NativeSourceTurn.Events.SelectedActor, purpose: nativeParticipantReadPlan, processing: true}
}
func TestDiplomaticPlanningRunCaptured(t *testing.T) {
	for _, mode := range []string{"complete", "strategy-exhausted", "borrowed", "older-phase"} {
		t.Run(mode, func(t *testing.T) {
			s := motivationRunCapture(t)
			if mode == "older-phase" {
				q := s.state.NativeSourceTurn.Events.Queue
				q[0], q[1] = q[1], q[0]
			}
			if mode == "strategy-exhausted" {
				// Exhaust after both policy writes but before strategic event consumption.
				s.state.NativeSourceTurn.Generation = math.MaxUint64 - 21
				s.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = s.state.NativeSourceTurn.Generation
			}
			ref := *s
			root := *s.state
			ref.state = &root
			if mode == "borrowed" {
				s.ctx = context.WithValue(context.Background(), struct{}{}, true)
				ref.ctx = s.ctx
			}
			err := ref.runMotivationsWithStrategy(false, callbackNeedsAdmission)
			if err != nil {
				t.Fatal(err)
			}
			if mode != "borrowed" && mode != "older-phase" {
				if err = beginNativeSourceEvent(ref.state, &ref); err != nil {
					t.Fatal(err)
				}
				err = ref.runStrategicSelectionEvent(callbackNeedsAdmission)
			}
			actual := s.runMotivationsWithStrategy(s.ctx == context.Background(), callbackNeedsAdmission)
			if (err != nil) != (mode == "strategy-exhausted") || (actual == nil) != (err == nil) || err != nil && err.Error() != actual.Error() || !reflect.DeepEqual(*s.state, root) {
				t.Fatal("full world or error differs", err, actual)
			}
		})
	}
}

func TestPrivateStrategyEntryRetainsSchedulerOnLateFailure(t *testing.T) {
	s := motivationRunCapture(t)
	s.state.NativeSourceTurn.Generation = math.MaxUint64 - 21
	s.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = s.state.NativeSourceTurn.Generation
	if err := s.runMotivationsWithStrategy(false, callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	before := s.state.NativeSourceTurn
	if err := s.continueStrategicSelection(); err == nil {
		t.Fatal("expected late strategic failure")
	}
	after := s.state.NativeSourceTurn
	if after == before || after.Events.Current == nil || after.Scheduler == nil || after.Scheduler != before.Scheduler {
		t.Fatal("private entry copied scheduler or lost entered callback")
	}
}

func BenchmarkDiplomaticPlanningRun(b *testing.B) {
	base := motivationRunCapture(b)
	for _, name := range []string{"separate", "joined"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				s := *base
				root := *base.state
				s.state = &root
				err := s.runMotivationsWithStrategy(name == "joined", callbackNeedsAdmission)
				if err == nil && name == "separate" {
					if err = beginNativeSourceEvent(s.state, &s); err == nil {
						err = s.runStrategicSelectionEvent(callbackNeedsAdmission)
					}
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
