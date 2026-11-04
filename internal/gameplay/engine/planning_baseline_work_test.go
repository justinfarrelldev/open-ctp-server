package engine

import (
	"reflect"
	"testing"
)

func TestEmptyOwnedResolutionAvoidsUnusedReplayBaselineCopy(t *testing.T) {
	state := runtimeStartedState(t)
	empty, err := planningResolutionBaseline(state, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(empty, State{}) {
		t.Fatal("empty resolution retained an unused world")
	}
	copied, err := planningResolutionBaseline(state, 1)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := canonicalClone(state)
	if err != nil || !reflect.DeepEqual(copied, reference) {
		t.Fatal("ordered replay baseline changed", err)
	}
	full := testing.AllocsPerRun(5, func() {
		if _, err := canonicalClone(state); err != nil {
			t.Fatal(err)
		}
	})
	narrow := testing.AllocsPerRun(5, func() {
		if _, err := planningResolutionBaseline(state, 0); err != nil {
			t.Fatal(err)
		}
	})
	t.Logf("empty baseline allocations %.0f; full clone %.0f", narrow, full)
	if narrow >= full {
		t.Fatal("empty queue still copies full world", narrow, full)
	}
	invalid := state
	invalid.SchemaVersion = -1
	for _, orders := range []int{0, 1} {
		if _, err := planningResolutionBaseline(invalid, orders); err == nil {
			t.Fatal("resolution skipped invariant admission", orders)
		}
	}
}
