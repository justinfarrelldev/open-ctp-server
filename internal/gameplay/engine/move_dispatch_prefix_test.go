package engine

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func capturedMoveOrderSession(t testing.TB) *nativeSourceResolutionSession {
	t.Helper()
	path := os.Getenv("CTP_MOVE_ORDER_FRONTIER")
	if path == "" {
		t.Skip("requires entered MoveOrder capture")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}

	var x struct {
		State                 State
		Command               Command
		Ref                   NativeSourceCallbackReference
		Task, Unit, To, Actor string
	}
	if e := json.Unmarshal(b, &x); e != nil {
		t.Fatal(e)
	}
	r, e := runtimeRulesForState(x.State)
	if e != nil {
		t.Fatal(e)
	}
	return &nativeSourceResolutionSession{state: &x.State, ctx: context.Background(), purpose: nativeParticipantExecute, processing: true, actor: x.Actor, command: &x.Command, runtime: r, matchedMove: &nativeSourceMatchedMoveBody{x.Ref, x.Task, x.Unit, x.To}}
}

func TestCapturedMoveDispatchPrefix(t *testing.T) {
	session := func() *nativeSourceResolutionSession { return capturedMoveOrderSession(t) }
	var e error
	t.Run("replaced-context", func(t *testing.T) { checkBorrowedJoinPoll(t, session(), NativeSourceEventMoveArmy) })
	old, group := session(), session()
	inputTurn := group.state.NativeSourceTurn
	inputQueue := inputTurn.Events.Current
	inputRecord, err := nativeSourceMoveRecord(group.state, group.actor)
	if err != nil {
		t.Fatal(err)
	}
	steps := len(inputRecord.Steps)
	one := func(s *nativeSourceResolutionSession) {
		if err := s.runNativeSourceMoveEvent(); err != nil {
			t.Fatal(err)
		}
	}
	one(old)
	if e = beginNativeSourceEvent(old.state, old); e != nil {
		t.Fatal(e)
	}
	one(old)
	if e = group.runNativeSourceMovePrefix(true); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(old.state, group.state) {
		t.Fatal("move prefix differs from two separate callbacks")
	}
	if inputTurn == group.state.NativeSourceTurn || inputQueue.Callback != NativeSourceCallbackMoveOrder || len(inputRecord.Steps) != steps {
		t.Fatal("published into borrowed input")
	}
	// A caller-provided context can introduce mutation on any poll. Its first
	// step must stop at the same publication boundary as the one-event path.
	borrowed := session()
	borrowed.ctx = context.WithValue(context.Background(), struct{}{}, 1)
	if err := borrowed.runNativeSourceMovePrefix(false); err != nil {
		t.Fatal(err)
	}
	if q := borrowed.state.NativeSourceTurn.Events.Queue; len(q) == 0 || q[0].Kind != NativeSourceEventMoveArmy {
		t.Fatal("crossed borrowed boundary")
	}
	// Fail at the second event entry, after the outer dispatch would have
	// published MoveOrder. Neither lose the receipt nor enter MoveArmy.
	nearLimit := func() *nativeSourceResolutionSession {
		s := session()
		h := s.state.NativeSourceTurn
		h.Generation = ^uint64(0) - 1
		h.Events.Current.CallbackFrameGeneration = h.Generation
		return s
	}
	a, bad := nearLimit(), nearLimit()
	one(a)
	want := beginNativeSourceEvent(a.state, a)
	got := bad.runNativeSourceMovePrefix(true)
	if want == nil || got == nil || want.Error() != got.Error() || !reflect.DeepEqual(a.state, bad.state) {
		t.Fatalf("entry failure: got %v, want %v with identical prior receipt", got, want)
	}
	// Capture setup and rule compilation are outside the measurement. Both
	// paths leave the supplied roots intact, so reset only the session header.
	saved := session()
	start := *saved.state
	cost := func(grouped bool) float64 {
		return testing.AllocsPerRun(2, func() {
			world := start
			s := *saved
			s.state = &world
			if grouped {
				if err := s.runNativeSourceMovePrefix(true); err != nil {
					t.Fatal(err)
				}
			} else {
				one(&s)
				if err := beginNativeSourceEvent(s.state, &s); err != nil {
					t.Fatal(err)
				}
				one(&s)
			}
		})
	}
	single, batch := cost(false), cost(true)
	if batch >= single {
		t.Fatalf("no private trial saving: %.0f >= %.0f", batch, single)
	}
	t.Logf("allocations for MoveOrder + MoveArmy: %.0f separate, %.0f grouped", single, batch)
	if q := group.state.NativeSourceTurn.Events.Queue; len(q) == 0 || q[0].Kind != NativeSourceEventMoveUnits {
		t.Fatal("advanced through physical MoveUnits")
	}
}

// The capture begins at MoveOrder, so re-create its producer's admitted world
// outside the measured callback. Both paths must leave the receipt and army
// begin flags in that world untouched even on a failed second entry.
func TestCapturedOwnedMoveSuccessor(t *testing.T) {
	for _, fail := range []bool{false, true} {
		s := capturedMoveOrderSession(t)
		if fail {
			h := s.state.NativeSourceTurn
			h.Generation = ^uint64(0) - 1
			h.Events.Current.CallbackFrameGeneration = h.Generation
		}
		s, _, err := s.ownedCallbackTrial()
		if err != nil {
			t.Fatal(err)
		}
		origin := *s.state
		a, _ := armyByID(&origin, origin.NativeSourceTurn.Events.Current.SubjectID)
		executed := a.NativeBegin.ExecutedThisTurn
		old := *s
		world := origin
		old.state = &world
		want := old.runNativeSourceMovePrefix(true)
		got := s.runMovePrefixAfterTask(true, nil)
		if (got == nil) != (!fail) || (want == nil) != (got == nil) || want != nil && want.Error() != got.Error() || !reflect.DeepEqual(s.state, old.state) || a.NativeBegin.ExecutedThisTurn != executed || &s.state.Tiles[0] != &origin.Tiles[0] {
			t.Fatal("dirty move result or ownership differs", want, got)
		}
	}
}
