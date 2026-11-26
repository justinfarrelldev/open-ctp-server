package engine

import (
	"context"
	"reflect"
	"testing"
)

func patiencePairSession(t *testing.T) *nativeSourceResolutionSession {
	t.Helper()
	s := unrankedMatchingFixture(t)
	s.processing = false
	h := s.state.NativeSourceTurn
	e := h.Events.Current
	e.Kind = NativeSourceEventPlayerPatience
	e.Callback = NativeSourceCallbackPlayerPatience
	h.Events.Queue = []NativeSourceEvent{{Kind: e.Kind, Actor: e.Actor, PlayerRound: e.PlayerRound, Turn: e.Turn, Serial: h.Events.NextSerial}}
	h.Events.NextSerial++
	return s
}

func TestDispatcherReadsFinishedFIFOOnce(t *testing.T) {
	s := patiencePairSession(t)
	root := *s.state
	run := func(ctx context.Context) (float64, State) {
		var result State
		alloc := testing.AllocsPerRun(4, func() {
			result = root
			trial := *s
			trial.state = &result
			trial.ctx = ctx
			if a, err := trial.runInline(); err != nil || a != nil {
				t.Fatal(err, a)
			}
		})
		return alloc, result
	}
	old, want := run(context.WithValue(context.Background(), struct{}{}, true))
	got, result := run(context.Background())
	if !reflect.DeepEqual(result, want) || result.NativeSourceTurn.Events.Consumed != 3 {
		t.Fatal("FIFO changed")
	}
	t.Logf("finished FIFO %.0f allocations vs %.0f", got, old)
	if got >= old {
		t.Fatal("repeated admission between finished FIFO and next event")
	}
}

func TestDispatcherReopensFinishedFIFOAfterBorrowedPoll(t *testing.T) {
	s := patiencePairSession(t)
	changed := false
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		h := s.state.NativeSourceTurn
		if h.Events.Current == nil && !changed {
			changed = true
			h.Scheduler.Slots[31].NewGoals = []NativeSourceGoal{{}}
			s.ctx = context.Background()
		}
		return nil
	}}
	if _, err := s.runInline(); !changed || err == nil || s.state.NativeSourceTurn.Events.Current != nil || len(s.state.NativeSourceTurn.Events.Queue) != 1 {
		t.Fatal(changed, err)
	}
}
