package engine

import (
	"context"
	"testing"
)

const malformedSchedulerWork = "unsupported/unknown source scheduler work"

func TestColdSchedulerWorkChecksThirtyThirdSlot(t *testing.T) {
	s := unrankedMatchingFixture(t)
	if err := validateNativeSourceSchedulerWork(*s.state, s.runtime); err != nil {
		t.Fatal(err)
	}
	registry := s.state.NativeSourceTurn.Scheduler
	registry.Slots = append(registry.Slots, NativeSourceSchedulerSlot{Work: &NativeSourceSchedulerWork{}})
	if err := validateNativeSourceSchedulerWork(*s.state, s.runtime); err == nil || err.Error() != malformedSchedulerWork {
		t.Fatalf("cold scan of slot 32: %v", err)
	}
}

func TestCityDefenseRiskChecksThirtyThirdSlotAfterBorrowedPoll(t *testing.T) {
	state := establishedSlotState(t)
	r, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	registry := state.NativeSourceTurn.Scheduler
	if err := validateNativeSourceSchedulerWork(state, r); err != nil {
		t.Fatal(err)
	}
	for i, selected := range registry.Slots {
		work := selected.Work
		if work == nil || work.Matching == nil || work.Matching.Move == nil {
			continue
		}
		actor := work.Matching.Callback.Actor
		if _, target, err := nativeSourceOwnCityDefenseRisk(context.Background(), state, actor, selected, r); err != nil || target == nil {
			continue
		}
		original := registry.Slots
		ctx := &schedulerPollAppender{Context: context.Background(), appendSlot: func() {
			registry.Slots = append(original, NativeSourceSchedulerSlot{Work: &NativeSourceSchedulerWork{}})
		}}
		_, _, err := nativeSourceOwnCityDefenseRisk(ctx, state, actor, registry.Slots[i], r)
		if err == nil || err.Error() != malformedSchedulerWork {
			t.Fatalf("post-poll cold scan of slot 32: %v", err)
		}
		return
	}
	t.Fatal("capture lacks a live DEFEND reader with retained Move")
}

type schedulerPollAppender struct {
	context.Context
	appendSlot func()
}

func (c *schedulerPollAppender) Err() error {
	c.appendSlot()
	return c.Context.Err()
}
