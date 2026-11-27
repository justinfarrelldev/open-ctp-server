package engine

import (
	"bytes"
	"testing"
)

func BenchmarkCapturedGuardedCheckpoints(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g, err := captureGuardedWorld(s, r)
		if err != nil {
			b.Fatal(err)
		}
		if ok, err := g.matches(s, r); !ok || err != nil {
			b.Fatal(ok, err)
		}
	}
}

func TestGuardSeparatesCheckpointBytes(t *testing.T) {
	payload := bytes.Repeat([]byte("scheduler"), 65536)
	w := &NativeSourceSchedulerWork{Matching: &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint(payload), Move: &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint([]byte{})}}, Sort: &NativeSourceMatchSort{Checkpoint: freezeSortCheckpoint([]byte{1})}}
	s := State{NativeSourceTurn: &NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: []NativeSourceSchedulerSlot{{Work: w}}}}}
	g, e := captureGuardedWorld(s, nil)
	if e != nil {
		t.Fatal(e)
	}
	if len(g.rest) > len(payload) {
		t.Fatalf("checkpoint still encoded in %d byte guard", len(g.rest))
	}
	check := func(want bool) {
		t.Helper()
		got, e := g.matches(s, nil)
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}
	check(true)
	flipPassByte(&w.Matching.Checkpoint, 0)
	check(false)
	flipPassByte(&w.Matching.Checkpoint, 0)
	check(true)
	w.Matching.Move.BeforeCheckpoint = freezePassCheckpoint(nil)
	check(false)
	w.Matching.Move.BeforeCheckpoint = freezePassCheckpoint([]byte{})
	w.Matching.Checkpoint, w.Sort.Checkpoint = w.Sort.Checkpoint.value(), freezeSortCheckpoint(w.Matching.Checkpoint.bytes())
	check(false)
}
