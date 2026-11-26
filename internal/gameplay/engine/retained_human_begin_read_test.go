package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestCapturedRetainedHumanBeginRead(t *testing.T) {
	s := establishedSlotState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		if slot.Work == nil || slot.Work.HumanSort == nil {
			continue
		}
		links, err := nativeSourceHumanSortHistoryLinks(slot.Work)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range links {
			ref := link.sorted.Callback
			v := newNativeSchedulerReferenceValidator(s, ref.Actor, r)
			w := &NativeSourceSchedulerWork{Matching: link.previous}
			ctx := context.Background()
			var owned nativeSourceHumanAllocation
			var read humanAllocationRead
			own := testing.AllocsPerRun(3, func() {
				owned, err = v.retainedHumanBegin(ctx, w, ref)
				if err != nil {
					t.Fatal(err)
				}
			})
			borrow := testing.AllocsPerRun(3, func() {
				read, err = v.readRetainedHumanBegin(ctx, w, ref)
				if err != nil {
					t.Fatal(err)
				}
			})
			if borrow >= own || !reflect.DeepEqual(owned, read.replay) {
				t.Fatalf("read %.0f owned %.0f", borrow, own)
			}
			if len(owned.Input.Goals) != 0 {
				id := read.replay.Input.Goals[0].ID
				owned.Input.Goals[0].ID = "overwritten"
				if read.replay.Input.Goals[0].ID != id {
					t.Fatal("writable result aliases retained read")
				}
			}
			bad := ref
			bad.ParticipantInvocation++
			if _, err = v.readRetainedHumanBegin(ctx, w, bad); err == nil {
				t.Fatal("accepted stale predecessor")
			}
			t.Logf("read %.0f owned %.0f", borrow, own)
			return
		}
	}
	t.Fatal("need established human sort")
}
