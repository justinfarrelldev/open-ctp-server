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
	take := func(field *[]byte) {
		v := *field
		if own {
			v = bytes.Clone(v)
		}
		blobs = append(blobs, v)
		*field = (*field)[:0]
	}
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
		return &m
	}
	for i := range sched.Slots {
		slot := &sched.Slots[i]
		if slot.Work == nil {
			continue
		}
		w := *slot.Work
		slot.Work = &w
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
	}
	return blobs
}
