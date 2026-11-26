package engine

import "slices"

// A terminal event write inside a detached trial may transfer scheduler data:
// no earlier header is exposed, and neither validation nor the FIFO operation
// writes it. This is a *writer* boundary, not a codec boundary: the selected
// historical and goal writers below can still change slice representations.
// Do not use at dispatcher ingress or in a handler retaining old slot pointers.
func privateEventWriterTurn(h *NativeSourceTurnState) *NativeSourceTurnState {
	return privateEventWriterSelecting(h, -1)
}

// A matching cycle continues writing its selected slot after publication to
// the private run. Detach that slot even when its writer preserves all values.
func privateEventWriterSelecting(h *NativeSourceTurnState, selected int) *NativeSourceTurnState {
	next := cloneSourceTurnWithoutScheduler(h)
	if h.Scheduler == nil {
		return next
	}
	scheduler := *h.Scheduler
	scheduler.Slots = slices.Clone(scheduler.Slots)
	for i := range scheduler.Slots {
		slot := &scheduler.Slots[i]
		if i == selected {
			*slot = cloneNativeSourceSchedulerSlot(*slot)
			continue
		}
		slot.Goals = privateEventWriterGoals(slot.Goals)
		slot.NewGoals = privateEventWriterGoals(slot.NewGoals)
		w := slot.Work
		if w != nil && (w.Matching != nil || w.Sort != nil || w.HumanSort != nil || len(w.HumanSortHistory) > 0 || len(w.MatchingHistory) > 0) {
			work := *w
			copySchedulerWriterHistory(&work, w)
			slot.Work = &work
		}
	}
	next.Scheduler = &scheduler
	return next
}

// The Explore writer materializes empty strategy overlays. All other goal
// copies preserve values, so only detach the row array on the first change.
func privateEventWriterGoals(goals []NativeSourceGoal) []NativeSourceGoal {
	out := goals
	copied := false
	for i, g := range goals {
		e := g.Evaluation
		if e != nil && e.Explore != nil && e.Explore.Strategy.Overlays == nil {
			if !copied {
				out = slices.Clone(goals)
				copied = true
			}
			out[i].Evaluation = cloneNativeSourceGoalEvaluation(e)
		}
	}
	return out
}
