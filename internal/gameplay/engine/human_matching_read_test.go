package engine

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func TestHumanMatchingObservationsDoNotCopyReplay(t *testing.T) {
	ctx := context.Background()
	id := retail.ScheduleIdentity{GameID: 461}
	in := retail.AllocationInput{Squads: []retail.AllocationSquad{{ID: "first"}}}
	p, err := newNativeSourceHumanMatching(ctx, id, in, NativeSourceCallbackReference{})
	if err != nil {
		t.Fatal(err)
	}
	inspect := func() {
		s, e := readHumanMatching(ctx, p, id)
		if e != nil || !s.emptyPredecessor() || !s.sameInput(in) {
			t.Fatal("incorrect historical observations", e)
		}
	}
	inspect()
	reference := humanAllocationRead{replay: nativeSourceHumanAllocation{Input: in}}
	equalityCost := testing.AllocsPerRun(20, func() {
		if !reference.sameInput(in) {
			t.Fatal("identity")
		}
	})
	if a := testing.AllocsPerRun(20, inspect); a > equalityCost {
		t.Fatalf("warm observation %.0f allocations vs equality alone %.0f", a, equalityCost)
	}
	owned, e := decodeNativeSourceHumanMatching(ctx, p, id)
	if e != nil {
		t.Fatal(e)
	}
	owned.Input.Squads[0].ID = "changed"
	inspect()
	other := id
	other.Pass++
	if _, e := readHumanMatching(ctx, p, other); e == nil {
		t.Fatal("rebound identity")
	}
	p.Human = false
	if _, e := readHumanMatching(ctx, p, id); e == nil {
		t.Fatal("rebound pass kind")
	}
	p.Human = true
	setPassByte(&p.Checkpoint, len(p.Checkpoint.raw)-1, '!')
	if _, e := readHumanMatching(ctx, p, id); e == nil {
		t.Fatal("corrupt exact bytes")
	}
}
