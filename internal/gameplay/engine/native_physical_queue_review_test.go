package engine

import "testing"

func TestNativePhysicalQueueCannotStripBindingAtActualRetirement(t *testing.T) {
	state := nativePhysicalQueueFixture(t, ControllerAI, "simultaneous")
	state = queueUpgrade(t, state, "upgrade-bound", "B")
	entries := state.AsTurnPolicyState().Queue
	state.Policy.Queue = nil
	if err := StartNativePhysicalQueueBatch(&state, entries); err != nil {
		t.Fatal(err)
	}
	stripped := entries[0]
	stripped.NativePhysicalBinding = nil
	if _, err := RetireNativePhysicalQueueEntry(&state, stripped); err == nil {
		t.Fatal("actual active server binding was stripped at retirement")
	}
	if len(state.AIObservationTrace.physicalQueue) != 1 {
		t.Fatal("failed retirement consumed actual binding")
	}
	if invalid, err := RetireNativePhysicalQueueEntry(&state, entries[0]); err != nil || invalid {
		t.Fatal("valid actual entry cannot retire after rejected stripped entry", invalid, err)
	}
}
