package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestSquadReadEpochEndsAtBorrowedPoll(t *testing.T) {
	s := unrankedMatchingFixture(t)
	ref, err := s.admitMatchCallback(NativeSourceCallbackProcessSquadChanges)
	if err != nil {
		t.Fatal(err)
	}
	s.ctx = &controllerRuleMutationContext{Context: context.Background(), calls: 1, mutate: func() {
		slots := s.state.NativeSourceTurn.Scheduler.Slots
		slots[len(slots)-1].Goals = nil
		s.ctx = context.Background()
	}}
	if err := s.processSquadsAtCurrentCallback(ref); err == nil {
		t.Fatal("did not validate foreign slot after borrowed poll")
	}
}

func TestSquadChangeReadEpoch(t *testing.T) {
	s := unrankedMatchingFixture(t)
	check := func(ctx context.Context) (State, float64) {
		var result State
		allocs := testing.AllocsPerRun(3, func() {
			trial := *s
			state := *s.state
			state.NativeSourceTurn = cloneNativeSourceTurn(state.NativeSourceTurn)
			trial.state = &state
			trial.ctx = ctx
			if err := trial.runUnrankedSquadChangesInTrial(); err != nil {
				t.Fatal(err)
			}
			result = state
		})
		return result, allocs
	}
	single, a := check(context.Background())
	separate, b := check(context.WithValue(context.Background(), struct{}{}, 1))
	if !reflect.DeepEqual(single, separate) {
		t.Fatal("read epoch changed squad result")
	}
	t.Logf("%.0f vs %.0f allocations", a, b)
	if a >= b*0.95 {
		t.Fatal("uninterrupted squad session repeated borrowed admission")
	}
}
