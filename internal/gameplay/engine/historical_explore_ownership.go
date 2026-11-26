package engine

import "encoding/json"

// A Sort often carries hundreds of separately mutable copies of one producer.
// Decode one representative per consecutive run into the private bid key. The
// original complete envelope still determines its byte limit. Only the four
// varying scalars come from the caller; no pointer or slice crosses this seam.
func packHistoricalExploreRows(rows []NativeSourceGoal) ([]NativeSourceGoal, []int) {
	var packed []NativeSourceGoal
	var indices []int
	base := 0
	fits := false
	for i := 1; i < len(rows); i++ {
		if sameExploreProducerRow(rows[base], rows[i]) {
			if i == base+1 {
				// Allow a full int64 priority and differing signs on zero witness
				// components (equal for DeepEqual, one more byte each on wire).
				wire, err := json.Marshal(rows[base].Evaluation)
				fits = err == nil && len(wire) <= (8<<10)-32
			}
			if fits {
				if indices == nil {
					packed = append(packed, rows[:i]...)
					indices = make([]int, len(rows))
					for j := 0; j < i; j++ {
						indices[j] = j
					}
				}
				indices[i] = len(packed) - 1
				continue
			}
		}
		base = i
		fits = false
		if indices != nil {
			indices[i] = len(packed)
			packed = append(packed, rows[i])
		}
	}
	if indices == nil {
		return rows, nil
	}
	return packed, indices
}

func sameExploreProducerRow(a, b NativeSourceGoal) bool {
	x, y := a.Evaluation, b.Evaluation
	if x == nil || y == nil || x.Explore == nil || y.Explore == nil || a.SettlementValue != nil || b.SettlementValue != nil {
		return false
	}
	a.Sequence, a.X, a.Y, a.Evaluation = b.Sequence, b.X, b.Y, nil
	b.Evaluation = nil
	if a != b {
		return false
	}
	u, v := *x, *y
	u.Explore, v.Explore = nil, nil
	if u != v {
		return false
	}
	p := *x.Explore
	p.Priority = y.Explore.Priority
	return equalHistoricalExplore(&p, y.Explore)
}
func unpackHistoricalExploreRows(owned, original []NativeSourceGoal, indices []int) []NativeSourceGoal {
	if indices == nil {
		return owned
	}
	rows := make([]NativeSourceGoal, len(indices))
	// Allocate the row-specific scalars in bulk. The nested strategy is
	// already detached by the decoder and is read-only inside the key.
	evaluations := make([]NativeSourceGoalEvaluation, len(rows)-len(owned))
	decisions := make([]NativeSourceExploreDecision, len(evaluations))
	n := 0
	for i, j := range indices {
		g := owned[j]
		if i != 0 && indices[i-1] == j {
			src := &original[i]
			g.Sequence, g.X, g.Y = src.Sequence, src.X, src.Y
			e, p := &evaluations[n], &decisions[n]
			n++
			*e = *g.Evaluation
			*p = *e.Explore
			p.Priority = src.Evaluation.Explore.Priority
			p.NeededWitness = src.Evaluation.Explore.NeededWitness
			e.Explore = p
			g.Evaluation = e
		}
		rows[i] = g
	}
	return rows
}
