package engine

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestClosedDispatchSchedulerLiveSlots(t *testing.T) {
	p := &NativeSourceSchedulerState{Slots: make([]NativeSourceSchedulerSlot, rules.OriginalMaxPlayers)}
	p.Slots[6].Goals = []NativeSourceGoal{{}}
	p.Slots[7].Goals = []NativeSourceGoal{{Evaluation: &NativeSourceGoalEvaluation{}}}
	p.Slots[14].NewGoals = []NativeSourceGoal{{Evaluation: &NativeSourceGoalEvaluation{}}}
	p.Slots[29].Work = newNativeSourceSchedulerWork("goal")
	p.Slots[30].Work = newNativeSourceSchedulerWork("goal")
	p.Slots[31].Work = newNativeSourceSchedulerWork("foreign")
	index := 29
	state := State{NativeSourceTurn: &NativeSourceTurnState{Scheduler: p}, Players: []Player{{ID: "late-source0", NativeIndex: &index}}}
	const want = uint32(1<<7 | 1<<14 | 1<<29 | 1<<31)
	if got := closedDispatchLiveSlots(state, []string{"goal"}); got != want {
		t.Fatalf("live dependency mask = %#x, want %#x", got, want)
	}
	p.Slots[30].Work.Squads = nil
	if got := closedDispatchLiveSlots(state, []string{"goal"}); got != want|1<<30 {
		t.Fatalf("nil constructor roster must replay: %#x", got)
	}
}

func TestClosedDispatchSchedulerAdmissionPreservesFirstError(t *testing.T) {
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	s, _ := nativeSourceYearCallback(t, &state, r, 1)
	admission := openClosedDispatchAdmission(context.Background(), s)
	if admission == nil {
		t.Fatal("background dispatch did not open a frontier")
	}
	state.NativeSourceTurn.Scheduler.Slots[31].Work = &NativeSourceSchedulerWork{}
	state.NativeSourceTurn.Events.NextSerial = 0
	assertError := func() {
		t.Helper()
		want := validateNativeSourceTurn(state, r)
		got := admission.validateChangedWorld(state, r)
		if want == nil || got == nil || got.Error() != want.Error() {
			t.Fatalf("closed = %v, cold = %v", got, want)
		}
	}
	assertError() // scheduler slot before event frontier
	state.NativeSourceTurn.Scheduler.Slots[30].InitialSquadBirths = &NativeSourceInitialSquadBirthArchive{Version: "invalid"}
	assertError() // global birth before slot and event frontier
	state.NativeSourceTurn.Scheduler.Version = "invalid"
	assertError() // scheduler envelope before slot and event frontier
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if openClosedDispatchAdmission(ctx, s) != nil {
		t.Fatal("borrowed dispatcher opened a frontier")
	}
	s.ctx = ctx
	if openClosedDispatchAdmission(context.Background(), s) != nil {
		t.Fatal("borrowed session opened a frontier")
	}
}

func TestClosedDispatchOrdinalMatchesColdEnteredState(t *testing.T) {
	fixture := func() (State, *nativeSourceResolutionSession) {
		state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
		s, _ := nativeSourceYearCallback(t, &state, r, 1)
		return state, s
	}
	for _, corrupt := range []bool{false, true} {
		cold, _ := fixture()
		owned, s := fixture()
		s.state = &owned
		if corrupt {
			for _, state := range []*State{&cold, &owned} {
				// Matching is a real slot dependency and must fail before the
				// independently corrupt FIFO frontier.
				state.NativeSourceTurn.Scheduler.Slots[31].Work.Matching = &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{}}
				state.NativeSourceTurn.Events.NextSerial = 0
			}
		}
		initial := owned.NativeSourceTurn
		kind := NativeSourceCallbackEnqueueBegin
		want := enterNativeSourceCallback(&cold, kind)
		got := openClosedDispatchAdmission(context.Background(), s).ordinal(&owned, kind)
		if corrupt {
			if want == nil || got == nil || got.Error() != want.Error() || owned.NativeSourceTurn != initial {
				t.Fatalf("rollback: closed %v, cold %v, original retained %v", got, want, owned.NativeSourceTurn == initial)
			}
		} else if want != nil || got != nil || !reflect.DeepEqual(cold.NativeSourceTurn, owned.NativeSourceTurn) {
			t.Fatalf("entered state: closed %v, cold %v", got, want)
		}
	}
}

func TestClosedDispatchInputInvalidation(t *testing.T) {
	state, r := nativeSourceYearFixture(t, sourceYearWarningScript, func(r *rules.RuntimeRules) { r.NativeSourceSchedulerVersion = rules.NativeSourceSchedulerVersion })
	s, want := nativeSourceYearCallback(t, &state, r, 1)
	a := openClosedDispatchAdmission(context.Background(), s)
	a.bindInput(true)
	if got, _, err := a.inputReference(s, want.Callback); err != nil || got != want || a.admitted != nil {
		t.Fatalf("first raw read: got %+v, err %v", got, err)
	}
	// An engine writer or unrestricted boundary discards even an in-place
	// receipt; keep revision and header identity unchanged in this control.
	a.bindInput(true)
	a.invalidateInput()
	state.NativeSourceTurn.Scheduler.Slots[31].Work.Matching = &NativeSourceMatchingPass{Batch: &NativeSourceMoveBatch{}}
	_, cold := CurrentNativeSourceCallbackReference(state, s.actor, want.Callback)
	_, _, reopened := a.inputReference(s, want.Callback)
	if cold == nil || reopened == nil || reopened.Error() != cold.Error() {
		t.Fatalf("reopened read accepted changed foreign work: closed %v, cold %v", reopened, cold)
	}
}
