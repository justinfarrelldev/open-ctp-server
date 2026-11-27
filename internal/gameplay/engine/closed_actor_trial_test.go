package engine

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestClosedActorTrialDoesNotEncodeWorldGuard(t *testing.T) {
	s := phaseTailSession(t)
	s.state.AIObservationTrace = nil
	s.sources.actorWriter = &LockedActorWriter{}
	run := func(closed bool) State {
		fork := s.actorCallbackTrial
		if closed {
			fork = s.closedActorCallbackTrial
		}
		tr, check, err := fork(actorNations)
		if err != nil {
			t.Fatal(err)
		}
		if err := check(); err != nil {
			t.Fatal(err)
		}
		return *tr.state
	}
	if !reflect.DeepEqual(run(false), run(true)) {
		t.Fatal("closed trial differs from guarded copy")
	}
	old := testing.AllocsPerRun(3, func() { run(false) })
	now := testing.AllocsPerRun(3, func() { run(true) })
	if now >= old {
		t.Fatalf("guarded %.0f closed %.0f", old, now)
	}
}

func TestClosedActorTrialRetainsGuardErrorPriority(t *testing.T) {
	s := phaseTailSession(t)
	s.state.AIObservationTrace = nil
	s.sources.actorWriter = &LockedActorWriter{}
	s.state.NativeSourceTurn.Scheduler = newNativeSourceScheduler()
	s.state.NativeSourceTurn.Scheduler.Slots[0].Goals = nil
	s.state.Cities = []City{{NativeEconomy: &NativeCityEconomyState{Happiness: math.NaN()}}}
	_, _, want := s.actorCallbackTrial(actorNations)
	_, _, got := s.closedActorCallbackTrial(actorNations)
	if want == nil || got == nil || reflect.TypeOf(want) != reflect.TypeOf(got) || want.Error() != got.Error() || !strings.Contains(got.Error(), "NaN") {
		t.Fatal("changed first error", want, got)
	}
}

func TestClosedActorTrialFallsBackAtBorrowedBoundary(t *testing.T) {
	s := phaseTailSession(t)
	s.sources.actorWriter = &LockedActorWriter{}
	s.state.AIObservationTrace = nil // The context alone must force a guarded trial.
	s.ctx = struct{ context.Context }{context.Background()}
	_, check, err := s.closedActorCallbackTrial(actorNations)
	if err != nil {
		t.Fatal(err)
	}
	s.state.Revision++
	if err = check(); err != ErrNativeSourceFrameUnavailable {
		t.Fatal("lost mutation guard", err)
	}
}
