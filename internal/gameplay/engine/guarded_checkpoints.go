package engine

import (
	"bytes"
	"slices"
)

// JSON represents a []byte as null or as injective base64. Preserve the null
// marker and the complete surrounding JSON structure, but compare the contents
// in traversal order instead of paying to base64-encode them twice. Only the
// paths to these leaves are copied; neither graph is ever modified in place.
func separateGuardCheckpoints(s *State, own bool) (blobs [][]byte) {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return nil
	}
	turn := *s.NativeSourceTurn
	sched := *turn.Scheduler
	turn.Scheduler = &sched
	s.NativeSourceTurn = &turn
	sched.Slots = slices.Clone(sched.Slots)
	take := func(v []byte) {
		if own {
			v = bytes.Clone(v)
		}
		blobs = append(blobs, v)
	}
	for i := range sched.Slots {
		slot := &sched.Slots[i]
		if slot.Work != nil {
			w := withoutWorkCheckpoints(slot.Work, take)
			slot.Work = &w
		}
	}
	return blobs
}

// Visit and then empty each base64 field on a shallow copy of its enclosing
// records. Both wire size accounting and guard comparison use the same shape.
func withoutWorkCheckpoints(original *NativeSourceSchedulerWork, visit func([]byte)) NativeSourceSchedulerWork {
	take := func(field *[]byte) { visit(*field); *field = (*field)[:0] }
	match := func(p *NativeSourceMatchingPass) *NativeSourceMatchingPass {
		if p == nil {
			return nil
		}
		m := *p
		take(&m.Checkpoint)
		if m.Move != nil {
			move := *m.Move
			take(&move.BeforeCheckpoint)
			m.Move = &move
		}
		if m.ClearOnly != nil {
			m.ClearOnly = copyMapValue(m.ClearOnly)
			take(&m.ClearOnly.BeforeCheckpoint)
		}
		if m.Paired != nil {
			m.Paired = copyMapValue(m.Paired)
			take(&m.Paired.FirstCheckpoint)
		}
		if m.NoActionTail != nil {
			m.NoActionTail = copyMapValue(m.NoActionTail)
			take(&m.NoActionTail.BeforeCheckpoint)
			take(&m.NoActionTail.PhysicalCheckpoint)
		}
		return &m
	}
	humanSort := func(s *NativeSourceHumanSort) *NativeSourceHumanSort {
		if s == nil {
			return nil
		}
		next := *s
		take(&next.Checkpoint)
		return &next
	}
	w := *original
	if w.Coastal != nil {
		w.Coastal = copyMapValue(w.Coastal)
		take(&w.Coastal.Checkpoint)
	}
	w.HumanSort = humanSort(w.HumanSort)
	w.HumanSortHistory = slices.Clone(w.HumanSortHistory)
	for i, s := range w.HumanSortHistory {
		w.HumanSortHistory[i] = humanSort(s)
	}
	if w.Sort != nil {
		sort := *w.Sort
		take(&sort.Checkpoint)
		w.Sort = &sort
	}
	w.Matching = match(w.Matching)
	w.MatchingHistory = slices.Clone(w.MatchingHistory)
	for j, h := range w.MatchingHistory {
		w.MatchingHistory[j] = match(h)
	}
	return w
}
