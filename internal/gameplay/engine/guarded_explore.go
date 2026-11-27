package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
)

// Only called on the path-copied slots produced by separateGuardCheckpoints.
// Keep the enclosing goal in its original position, including its creation
// reference; remove only the evaluation, which has an independent witness.
type guardedExploreRow struct {
	slot, index int
	evaluation  *NativeSourceGoalEvaluation
}

func captureGuardExplore(s State) (rows []guardedExploreRow) {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return nil
	}
	slots := s.NativeSourceTurn.Scheduler.Slots
	for i := range slots {
		goals := slots[i].Goals
		cloned := false
		for j, g := range goals {
			if g.Evaluation == nil {
				continue
			}
			e := copySimpleExploreEvaluation(g.Evaluation)
			if e == nil {
				continue
			}
			if !cloned {
				slots[i].Goals = slices.Clone(goals)
				cloned = true
			}
			slots[i].Goals[j].Evaluation = nil
			rows = append(rows, guardedExploreRow{i, j, e})
		}
	}
	return rows
}
func matchGuardExplore(s State, rows []guardedExploreRow) bool {
	if len(rows) == 0 {
		return true
	}
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return false
	}
	slots := s.NativeSourceTurn.Scheduler.Slots
	last := -1
	for _, row := range rows {
		if row.slot >= len(slots) || row.index >= len(slots[row.slot].Goals) {
			return false
		}
		goals := slots[row.slot].Goals
		actual := goals[row.index].Evaluation
		if !sameGuardExplore(row.evaluation, actual) {
			return false
		}
		if last != row.slot {
			goals = slices.Clone(goals)
			slots[row.slot].Goals = goals
			last = row.slot
		}
		goals[row.index].Evaluation = nil
	}
	return true
}
func sameGuardExplore(a, b *NativeSourceGoalEvaluation) bool {
	if b == nil {
		return false
	}
	if b.Explore != nil && sameTypedExploreEvaluation(a, b) {
		return true
	}
	// A typed mismatch alone is not wire inequality. Leave a failed encoding
	// in the world so its full snapshot still produces the first marshal error.
	actual, err := json.Marshal(b)
	if err != nil {
		return false
	}
	before, err := json.Marshal(a)
	return err == nil && bytes.Equal(before, actual)
}

// Both evaluations have Explore rows; no JSON-equivalence fallback here.
func sameTypedExploreEvaluation(a, b *NativeSourceGoalEvaluation) bool {
	x, y := *a, *b
	x.Explore, y.Explore = nil, nil
	if x == y && equalHistoricalExplore(a.Explore, b.Explore) {
		// Numeric equality merges -0 and 0, but encoding/json does not.
		f, g := a.Explore.NeededWitness, b.Explore.NeededWitness
		if math.Float64bits(f.Attack) == math.Float64bits(g.Attack) && math.Float64bits(f.Defense) == math.Float64bits(g.Defense) && math.Float64bits(f.Ranged) == math.Float64bits(g.Ranged) && math.Float64bits(f.Value) == math.Float64bits(g.Value) && math.Float64bits(f.LandBombard) == math.Float64bits(g.LandBombard) && math.Float64bits(f.WaterBombard) == math.Float64bits(g.WaterBombard) && math.Float64bits(f.AirBombard) == math.Float64bits(g.AirBombard) {
			return true
		}
	}
	return false
}
