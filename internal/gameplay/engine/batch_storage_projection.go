package engine

import "slices"

// Only for synchronous snapshot encoding, never a world sent to a handler or
// kept as a publication. The local snapshot is separately codec-copied; any
// differing publication fields are also codec-copied before the call returns.
// Within this interval a writer that merely detaches an unchanged value need
// not clone it for a read-only encoder. Preserve representation-changing writes.
func batchStorageCopy(state State) (State, error) {
	h := state.NativeSourceTurn
	if h == nil || h.Scheduler == nil {
		return normalizedStorageCopy(state)
	}
	state.NativeSourceTurn = nil
	state = cloneStateForNormalization(state)
	n := cloneSourceTurnWithoutScheduler(h)
	sc := *h.Scheduler
	sc.Slots = slices.Clone(sc.Slots)
	for i := range sc.Slots {
		s := &sc.Slots[i]
		s.Goals = projectBatchStorageGoals(s.Goals)
		s.NewGoals = projectBatchStorageGoals(s.NewGoals)
		if s.Work != nil {
			w := *s.Work
			copySchedulerWriterHistory(&w, s.Work)
			s.Work = &w
		}
	}
	n.Scheduler = &sc
	state.NativeSourceTurn = n
	if err := normalizeState(&state); err != nil {
		return State{}, err
	}
	return state, nil
}

// The ordinary Goal writer copies all goal/evaluation fields, including the
// nested Explore strategy. append([]string{}, overlays...) changes a nil
// overlay list to empty. Leave that and complex decisions on the real writer.
func projectBatchStorageGoals(rows []NativeSourceGoal) []NativeSourceGoal {
	out := rows
	copied := false
	for i, g := range rows {
		e := g.Evaluation
		if e == nil {
			continue
		}
		if e.Explore != nil && e.Explore.Strategy.Overlays != nil {
			v := *e
			v.Explore = nil
			if v == (NativeSourceGoalEvaluation{Callback: e.Callback, Unavailable: e.Unavailable}) {
				continue
			}
		}
		if !copied {
			out = slices.Clone(rows)
			copied = true
		}
		out[i].Evaluation = cloneNativeSourceGoalEvaluation(e)
	}
	return out
}
