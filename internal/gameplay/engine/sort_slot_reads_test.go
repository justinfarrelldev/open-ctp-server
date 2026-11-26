package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestCapturedSortSharesSlotHistory(t *testing.T) {
	s := establishedSlotState(t)
	r, e := runtimeRulesForState(s)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	for i := range s.NativeSourceTurn.Scheduler.Slots {
		w := s.NativeSourceTurn.Scheduler.Slots[i].Work
		if w == nil || w.Sort == nil || len(w.GoalRemovals) == 0 {
			continue
		}
		actor := w.Sort.Callback.Actor
		v := nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(s, actor, r), work: w}
		if e = v.validateHistory(); e != nil {
			t.Fatal(e)
		}
		if v.previous == nil || v.previous.Digest != w.Sort.PreviousDigest {
			continue
		}
		cold, e := nativeSourceSortSchedule(ctx, s, actor, w, r)
		if e != nil {
			t.Fatal(e)
		}
		hot, e := v.sortSchedule(ctx)
		if e != nil || !reflect.DeepEqual(hot.Checkpoint(), cold.Checkpoint()) {
			t.Fatal("different sort", e)
		}
		coldWork := testing.AllocsPerRun(5, func() {
			if _, e := nativeSourceSortSchedule(ctx, s, actor, w, r); e != nil {
				t.Fatal(e)
			}
		})
		warmWork := testing.AllocsPerRun(5, func() {
			if _, e := v.sortSchedule(ctx); e != nil {
				t.Fatal(e)
			}
		})
		if warmWork >= coldWork {
			t.Fatalf("no saving: %.0f vs %.0f", warmWork, coldWork)
		}
		t.Logf("%.0f vs %.0f", warmWork, coldWork)
		old := v.previous.Callback
		mutator := &controllerRuleMutationContext{Context: ctx, calls: 1, mutate: func() { v.previous.Callback.FrameGeneration = 0 }}
		if _, err := v.sortSchedule(mutator); err == nil || mutator.calls < 2 {
			t.Fatal("borrowed callback changed the predecessor, but Sort reused its earlier admission")
		}
		v.previous.Callback = old
		w.GoalRemovals[0].Callback.EventSerial = s.NativeSourceTurn.Events.NextSerial
		if _, e := v.goalRemovalSet(w); e == nil {
			t.Fatal("accepted malformed removal")
		}
		return
	}
	t.Fatal("no captured AI predecessor")
}
