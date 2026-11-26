package engine

import (
	"math"
	"strings"
	"testing"
)

func TestGuardSeparatesExploreRows(t *testing.T) {
	p := &NativeSourceExploreDecision{Version: strings.Repeat("policy", 50)}
	e := &NativeSourceGoalEvaluation{Explore: p}
	rows := []NativeSourceGoal{{Evaluation: e}, {}}
	s := State{NativeSourceTurn: &NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: []NativeSourceSchedulerSlot{{Goals: rows}}}}}
	g, err := captureGuardedWorld(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(g.rest), p.Version) {
		t.Fatal("explore still encoded")
	}
	check := func(want bool) {
		t.Helper()
		v, err := g.matches(s, nil)
		if err != nil || v != want {
			t.Fatal(v, err)
		}
	}
	check(true)
	p.NeededWitness.Value = math.Copysign(0, -1)
	check(false)
	p.NeededWitness.Value = 0
	check(true)
	rows[0], rows[1] = rows[1], rows[0]
	check(false)
	rows[0], rows[1] = rows[1], rows[0]
	p.Strategy.Overlays = []string{}
	check(false)
	p.Strategy.Overlays = nil
	p.MapCallback.Actor = "changed"
	check(false)
	p.NeededWitness.Attack = math.NaN()
	if _, err = g.matches(s, nil); err == nil {
		t.Fatal("missed later encoding failure")
	}
}
