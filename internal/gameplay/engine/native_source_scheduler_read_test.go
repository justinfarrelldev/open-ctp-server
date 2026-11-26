package engine

import (
	"context"
	"testing"
)

func TestEventInputSchedulerReadEndsAtBorrowedPoll(t *testing.T) {
	s := unrankedMatchingFixture(t)
	measure := func(read schedulerInputRead) float64 {
		return testing.AllocsPerRun(4, func() {
			if err := read.check(context.Background(), *s.state, s.runtime); err != nil {
				t.Fatal(err)
			}
		})
	}
	if measure(schedulerAlreadyChecked) >= measure(schedulerNeedsCheck) {
		t.Fatal("event repeated ingress check")
	}
	s.state.NativeSourceTurn.Scheduler.Slots[31].NewGoals = []NativeSourceGoal{{}}
	if err := schedulerAlreadyChecked.check(context.TODO(), *s.state, s.runtime); err == nil {
		t.Fatal("inherited scheduler after non-background checkpoint")
	}
}
