package engine

import (
	"context"
	"testing"
)

func TestRetiredFoundingPolicyUsesCheckpointWhenLiveGoalIsGone(t *testing.T) {
	state, actor, w, r := nativeCompletionHistoryCapture(t)
	v := &nativeMatchingWorkValidation{nativeSchedulerReferenceValidator: newNativeSchedulerReferenceValidator(state, actor, r), work: w}
	var c retiredFoundingCache
	if e := v.validateHistoryWithCache(&c, nil); e != nil {
		t.Fatal(e)
	}
	entry := c.entries[0]
	if entry == nil {
		t.Fatal("missing retained prefix")
	}
	p := entry.passes[0]
	player, _ := playerByIDValue(state, actor)
	slot := &state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	slot.Goals = nil
	measure := func(typ string) float64 {
		return testing.AllocsPerRun(4, func() {
			remove, err := completionPolicyWithRetainedType(context.Background(), state, actor, entry.goalID, p, r, typ)
			if err != nil || remove != entry.remove {
				t.Fatal(remove, err)
			}
		})
	}
	cold, warm := measure(""), measure(entry.retainedGoalType)
	t.Logf("retired founding without live goal %.0f -> %.0f allocations", cold, warm)
	if cold <= warm {
		t.Fatal("reopened original schedule on exact prefix")
	}
}
