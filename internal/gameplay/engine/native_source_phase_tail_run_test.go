package engine

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func phaseTailSession(t *testing.T, configure ...func(*rules.RuntimeRules)) *nativeSourceResolutionSession {
	t.Helper()
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, configure...)
	h := state.NativeSourceTurn
	h.Stage, h.Generation, h.Actor = NativeSourceStageDispatch, 3, "normal"
	h.Events.SelectedActor = "normal"
	round := int32(1)
	nationForID(&state, "nation-normal").NativeParticipant.SourceRound = &round
	state.Phase.ActivePlayerIndex = 0
	h.Events.Queue = []NativeSourceEvent{{Kind: NativeSourceEventFinishBegin, Actor: "normal", Turn: 1, PlayerRound: 1, Serial: 1}}
	h.Events.NextSerial = 2
	state.AIObservationTrace = &aiObservationTrace{cities: []AICityObservation{{CityID: "city"}}}
	s := &nativeSourceResolutionSession{state: &state, runtime: r, ctx: context.Background(), actor: "normal", processing: true}
	if err := beginNativeSourceEvent(&state, s); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestPrivatePhaseTailConsumptionTransfersScheduler(t *testing.T) {
	trial := phaseTailSession(t, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventFinishBuildPhase, Actor: trial.actor}); err != nil {
		t.Fatal(err)
	}
	owned := trial.state.NativeSourceTurn
	if err := trial.finishPrivateInsertedEvent(); err != nil {
		t.Fatal(err)
	}
	if owned.Scheduler == nil || owned.Scheduler != trial.state.NativeSourceTurn.Scheduler || owned.Events.Current == nil || trial.state.NativeSourceTurn.Events.Current != nil {
		t.Fatal("private consumption copied scheduler or modified input events")
	}
}
func TestPhaseTailRunMatchesSeparateCallbacks(t *testing.T) {
	s := phaseTailSession(t)
	ref := *s
	state := *s.state
	ref.state = &state
	for i, run := range []func() error{ref.runFinishBeginEvent, ref.runFinishBuildPhaseEvent, ref.runStartMovePhaseEvent} {
		if i > 0 {
			if err := beginNativeSourceEvent(ref.state, &ref); err != nil {
				t.Fatal(err)
			}
		}
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); err != nil || !reflect.DeepEqual(state, *s.state) {
		t.Fatal("phase run differs from separate callbacks", err)
	}
}
func TestPhaseTailRunBorrowedMutation(t *testing.T) {
	s := phaseTailSession(t)
	h := s.state.NativeSourceTurn
	s.ctx = &controllerRuleMutationContext{Context: context.Background(), mutate: func() { s.state.AIObservationTrace.cities[0].CityID = "changed" }}
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); !errors.Is(err, ErrNativeSourceFrameUnavailable) || s.state.NativeSourceTurn != h {
		t.Fatal("published despite changed trace", err)
	}
}

// Separate full-world callback oracle from before the run optimization.
func (s *nativeSourceResolutionSession) runFinishBeginEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackFinishBegin, "FinishBeginTurn", NativeSourceEventFinishBuildPhase)
}

// PlayerEvent.cpp624–644: the server has no active retail network client;
// append StartMovePhase at TAIL, never inline and never via a phase-mode flag.
func (s *nativeSourceResolutionSession) runFinishBuildPhaseEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackFinishBuildPhase, "FinishBuildPhase", NativeSourceEventStartMovePhase)
}

// PlayerEvent.cpp646–683: robot-specific block is commented out; the real
// non-client branch appends AIFinishBeginTurn. Governor work is NOT performed
// or claimed here; the next actual callback must execute its source body.
func (s *nativeSourceResolutionSession) runStartMovePhaseEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackStartMovePhase, "StartMovePhase", NativeSourceEventAIFinishBegin)
}

func (s *nativeSourceResolutionSession) runSourcePhaseTailEvent(callback NativeSourceCallbackKind, scriptEvent string, next NativeSourceEventKind) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	before, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if !nativeSourcePlayerScriptsExclude(s.runtime, scriptEvent) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, callback)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, callback, s.actor); err != nil {
		return err
	}
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: next, Actor: s.actor}); err != nil {
		return err
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	same, err := before.matches(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !same {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}

func TestPhaseTailRunLeavesOlderFIFOHead(t *testing.T) {
	s := phaseTailSession(t)
	p := s.state.NativeSourceTurn.Events
	p.Queue = append(p.Queue, NativeSourceEvent{Serial: p.NextSerial, Kind: NativeSourceEventBeginAgreements, Actor: s.actor, Turn: 1, PlayerRound: 1})
	p.NextSerial++
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); err != nil {
		t.Fatal(err)
	}
	p = s.state.NativeSourceTurn.Events
	if p.Current != nil || p.Consumed != 1 || len(p.Queue) != 2 || p.Queue[0].Kind != NativeSourceEventBeginAgreements || p.Queue[1].Kind != NativeSourceEventFinishBuildPhase {
		t.Fatal("older tail skipped", p)
	}
}
func TestPhaseTailRunSecondEntryFailureRollsBack(t *testing.T) {
	s := phaseTailSession(t)
	s.state.NativeSourceTurn.Generation = ^uint64(0) - 1
	s.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = s.state.NativeSourceTurn.Generation
	ref := *s
	state := *s.state
	ref.state = &state
	if err := ref.runFinishBeginEvent(); err != nil {
		t.Fatal(err)
	}
	want := beginNativeSourceEvent(ref.state, &ref)
	h := s.state.NativeSourceTurn
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); want == nil || err == nil || err.Error() != want.Error() || s.state.NativeSourceTurn != h {
		t.Fatal("different entry failure or partial publication", err, want)
	}
}

func TestPhaseTailRunCancellationRollsBack(t *testing.T) {
	s := phaseTailSession(t)
	h := s.state.NativeSourceTurn
	s.ctx = &nativeCancelAfterChecks{Context: context.Background(), limit: 8}
	if err := s.runPhaseTailCallbacks(callbackNeedsAdmission); !errors.Is(err, context.Canceled) || s.state.NativeSourceTurn != h {
		t.Fatal("published cancelled tail", err)
	}
}
