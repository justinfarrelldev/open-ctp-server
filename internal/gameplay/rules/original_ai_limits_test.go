package rules

import (
	"fmt"
	"math"
	"testing"
)

// Purpose: source-justified literal outcomes for Scheduler::GetMaxEvalExec,
// including signed flooring and all EvalPerCity/ExecPerCity/PerCity combinations.
// Expected values are not calculated by the implementation under test. These
// are Go-only arithmetic fixtures, NOT an independent full retail-AI oracle.
func TestOriginalAIGoalLimitsSourceFixtures(t *testing.T) {
	cities := []int{0, 1, 7, 10, 100, 123}
	cases := []struct {
		rate   float64
		floors [6]int
	}{
		{-0.1, [6]int{0, -1, -1, -1, -10, -13}},
		{-1.5, [6]int{0, -2, -11, -15, -150, -185}},
		{0, [6]int{0, 0, 0, 0, 0, 0}},
		{0.1, [6]int{0, 0, 0, 1, 10, 12}},
		// Binary double 0.29 * 100 is just below 29; retail applies floor.
		{0.29, [6]int{0, 0, 2, 2, 28, 35}},
		{1, [6]int{0, 1, 7, 10, 100, 123}},
		{1.5, [6]int{0, 1, 10, 15, 150, 184}},
		{25, [6]int{0, 25, 175, 250, 2500, 3075}},
	}
	for i, eval := range cases {
		exec := cases[len(cases)-1-i]
		for cityIndex, count := range cities {
			for flags := 0; flags < 8; flags++ {
				t.Run(fmt.Sprintf("eval-%g/exec-%g/cities-%d/flags-%d", eval.rate, exec.rate, count, flags), func(t *testing.T) {
					t.Log("Purpose: source multiplication/floor with independent per-city flag OR semantics")
					wantEval, wantExec := eval.floors[1], exec.floors[1]
					if flags&1 != 0 || flags&4 != 0 {
						wantEval = eval.floors[cityIndex]
					}
					if flags&2 != 0 || flags&4 != 0 {
						wantExec = exec.floors[cityIndex]
					}
					element := OriginalAIGoalElement{GoalID: "GOAL_ROOT", MaxEval: eval.rate, MaxExec: exec.rate, EvalPerCity: flags&1 != 0, ExecPerCity: flags&2 != 0, PerCity: flags&4 != 0}
					gotEval, gotExec, err := element.Limits(count)
					if err != nil || gotEval != wantEval || gotExec != wantExec {
						t.Fatalf("limits=(%d,%d,%v), want (%d,%d)", gotEval, gotExec, err, wantEval, wantExec)
					}
				})
			}
		}
	}
}

// Purpose: signed negative work limits are representable in the original and
// suppress matching through the scheduler's count < limit check. They are not
// overflow and must not be silently clamped to zero or rejected as a new rule.
func TestOriginalAIGoalLimitsPreserveSignedFloor(t *testing.T) {
	for _, tc := range []struct {
		eval, exec         float64
		cities             int
		perCity            bool
		wantEval, wantExec int
	}{
		{-0.1, -1.5, 1, false, -1, -2},
		{-0.1, -1.5, 7, true, -1, -11},
		{-32768, 32767.9, 1, false, -32768, 32767},
		{-0.1, 1, 0, true, 0, 0},
	} {
		e, x, err := (OriginalAIGoalElement{MaxEval: tc.eval, MaxExec: tc.exec, PerCity: tc.perCity}).Limits(tc.cities)
		if err != nil || e != tc.wantEval || x != tc.wantExec {
			t.Fatalf("signed floor=(%d,%d,%v), want (%d,%d)", e, x, err, tc.wantEval, tc.wantExec)
		}
	}
}

// Purpose: do not reproduce undefined/out-of-range double-to-sint16 conversion
// from the original scheduler. Reject invalid policies instead of wrapping or
// silently capping their priorities/work. The deviation is documented explicitly.
func TestOriginalAIGoalLimitInvalidInputs(t *testing.T) {
	for _, tc := range []struct {
		name    string
		element OriginalAIGoalElement
		cities  int
	}{
		{"negative-cities", OriginalAIGoalElement{MaxEval: 1, MaxExec: 1}, -1},
		{"negative-overflow", OriginalAIGoalElement{MaxEval: -32768.1}, 1},
		{"nan", OriginalAIGoalElement{MaxEval: math.NaN()}, 1},
		{"inf", OriginalAIGoalElement{MaxExec: math.Inf(1)}, 1},
		{"overflow", OriginalAIGoalElement{MaxEval: 32768}, 1},
		{"per-city-overflow", OriginalAIGoalElement{MaxExec: 32767, ExecPerCity: true}, 2},
		{"multiplication-overflow", OriginalAIGoalElement{MaxEval: math.MaxFloat64, PerCity: true}, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := tc.element.Limits(tc.cities); err == nil {
				t.Fatal("invalid goal limit accepted")
			}
		})
	}
	if e, x, err := (OriginalAIGoalElement{MaxEval: 32767.9, MaxExec: 0.9}).Limits(1); err != nil || e != 32767 || x != 0 {
		t.Fatalf("in-range floor boundary=%d %d %v", e, x, err)
	}
}
