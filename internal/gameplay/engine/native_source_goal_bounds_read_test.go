package engine

import (
	"context"
	"testing"
)

func TestGoalBoundsReadEpoch(t *testing.T) {
	s := unrankedMatchingFixture(t)
	check := func(read *goalBoundsRead) {
		t.Helper()
		a, k, e := read.own(s)
		want, wk, we := OwnNativeSourceEmpireBounds(*s.state, s.actor)
		if e != nil || we != nil || a != want || k != wk {
			t.Fatal(a, k, e, want, wk, we)
		}
	}
	independent := testing.AllocsPerRun(4, func() { var a, b goalBoundsRead; check(&a); check(&b) })
	paired := testing.AllocsPerRun(4, func() { var a goalBoundsRead; check(&a); check(&a) })
	if paired >= independent {
		t.Fatal("no bounds admission shared")
	}
	s.ctx = context.WithValue(context.Background(), struct{}{}, 1)
	var a goalBoundsRead
	check(&a)
	s.state.NativeSourceTurn.Scheduler.Slots[31].NewGoals = []NativeSourceGoal{{}}
	if _, _, err := a.own(s); err == nil {
		t.Fatal("borrowed read missed foreign corruption")
	}
}
