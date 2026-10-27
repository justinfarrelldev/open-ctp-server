package rules

import (
	"fmt"
	"math"
	"strconv"
)

// OriginalAIGoalElement is the source-order strategy.cdb GoalElement, not a new
// heuristic priority. Optional limit flags retain independent OR semantics.
type OriginalAIGoalElement struct {
	GoalID                            string
	Priority                          int
	MaxEval, MaxExec                  float64
	EvalPerCity, ExecPerCity, PerCity bool
}

func finiteOriginalAI(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

// Limits ports Scheduler::GetMaxEvalExec multiplication followed by floor. The
// original's out-of-range double-to-sint16 conversion is not reproduced: invalid
// nonfinite/overflowed work limits return an error, never wrap or cap. Signed
// in-range negative limits are preserved; the scheduler uses them to match none.
func (e OriginalAIGoalElement) Limits(cities int) (int, int, error) {
	if cities < 0 || !finiteOriginalAI(e.MaxEval) || !finiteOriginalAI(e.MaxExec) {
		return 0, 0, fmt.Errorf("invalid original AI goal limit input")
	}
	eval, exec := e.MaxEval, e.MaxExec
	if e.EvalPerCity || e.PerCity {
		eval *= float64(cities)
	}
	if e.ExecPerCity || e.PerCity {
		exec *= float64(cities)
	}
	eval, exec = math.Floor(eval), math.Floor(exec)
	if !finiteOriginalAI(eval) || !finiteOriginalAI(exec) || eval < math.MinInt16 || exec < math.MinInt16 || eval > math.MaxInt16 || exec > math.MaxInt16 {
		return 0, 0, fmt.Errorf("original AI goal limit exceeds signed 16-bit source range")
	}
	return int(eval), int(exec), nil
}

// StrategyGoals reads this record's own goal elements. It intentionally does NOT
// pretend to implement StrategyRecord::Merge or Diplomat's active strategy stack;
// preserving those semantics is a separate controller/persistence port.
func (c OriginalAICatalog) StrategyGoals(id string) ([]OriginalAIGoalElement, error) {
	if err := validateOriginalAI(c); err != nil {
		return nil, err
	}
	record, ok := c.Record("Strategy", id)
	if !ok {
		return nil, fmt.Errorf("original AI strategy %q not found", id)
	}
	return originalAIStrategyGoals(record.Fields)
}

func originalAIStrategyGoals(fields []RetailRawField) ([]OriginalAIGoalElement, error) {
	var goals []OriginalAIGoalElement
	for _, field := range fields {
		if field.Key != "GoalElement" {
			continue
		}
		element := OriginalAIGoalElement{GoalID: field.FirstValue("Goal"), EvalPerCity: field.HasFlag("EvalPerCity"), ExecPerCity: field.HasFlag("ExecPerCity"), PerCity: field.HasFlag("PerCity")}
		if element.GoalID == "" {
			return nil, fmt.Errorf("strategy contains GoalElement without a Goal")
		}
		// Types, ranges and references have already been checked above. Missing
		// numeric values preserve the generated record constructor's zero defaults.
		if value := field.FirstValue("Priority"); value != "" {
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil {
				return nil, err
			}
			element.Priority = int(n)
		}
		if value := field.FirstValue("MaxEval"); value != "" {
			n, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return nil, err
			}
			element.MaxEval = n
		}
		if value := field.FirstValue("MaxExec"); value != "" {
			n, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return nil, err
			}
			element.MaxExec = n
		}
		goals = append(goals, element)
	}
	return goals, nil
}
