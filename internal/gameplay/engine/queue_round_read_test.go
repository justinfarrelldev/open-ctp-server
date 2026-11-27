package engine

import (
	"encoding/json"
	"os"
	"testing"
)

// An unclassified head stops just after its participant has been checked.
// This isolates the participant read from the required FIFO writer copy.
func TestCapturedNonBeginQueueReadsRoundWithoutOwningParticipant(t *testing.T) {
	path := os.Getenv("CTP_QUEUED_ENTRY_CAPTURE")
	if path == "" {
		t.Skip("set a captured raw FIFO ingress")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	e := &state.NativeSourceTurn.Events.Queue[0]
	e.Kind = "test-unknown-head"
	alloc := func(f func()) float64 { return testing.AllocsPerRun(8, f) }
	plain := alloc(func() {
		c, err := validatedParticipantCursor(state, e.Actor, r)
		if err != nil || c == nil || c.SourceRound == nil {
			t.Fatalf("participant: %v", err)
		}
	})
	owned := alloc(func() {
		c, err := nativeParticipantCursorFor(state, e.Actor, r)
		if err != nil || c == nil || c.SourceRound == nil {
			t.Fatalf("owned participant: %v", err)
		}
	})
	got := alloc(func() {
		err := beginValidatedNativeSourceEvent(&state, r, cloneNativeSourceTurn, nil)
		if err != ErrNativeSourceTurnCallbacksUnavailable {
			t.Fatalf("unknown head: %v", err)
		}
	})
	// Use the same build's owned control. Race instrumentation can add a
	// few fixed allocations around an interface call without copying a row.
	if owned <= plain+12 || got > plain+(owned-plain)/4 {
		t.Fatalf("non-Begin entry %.0f allocations, round-only %.0f, owned cursor %.0f", got, plain, owned)
	}
}
