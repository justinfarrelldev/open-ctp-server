package engine

import (
	"bytes"
	"slices"
)

// JSON represents a []byte as null or as injective base64. Preserve the null
// marker and the complete surrounding JSON structure, but compare the contents
// in traversal order instead of paying to base64-encode them twice. Only the
// paths to these leaves are copied; neither graph is ever modified in place.
func separateGuardCheckpoints(s *State, own bool) (blobs [][]byte, sealed []passCheckpoint) {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Scheduler == nil {
		return nil, nil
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
			history := slot.Work.MatchingHistory
			w := withoutLiveWorkCheckpoints(slot.Work, take, func(p passCheckpoint) { sealed = append(sealed, p) })
			// Keep order and null positions. A sealed string has no writable
			// aliases, so an owning guard need not copy its checkpoint bytes.
			for i, archive := range history {
				var image passCheckpoint
				if archive != nil && archive.record != nil && archive.record.wire != "" {
					image = passCheckpoint{present: true, raw: archive.record.wire}
					w.MatchingHistory[i] = nil
				}
				sealed = append(sealed, image)
			}
			slot.Work = &w
		}
	}
	return blobs, sealed
}

// Visit and then empty each base64 field on a shallow copy of its enclosing
// records. Both wire size accounting and guard comparison use the same shape.
func withoutLiveWorkCheckpoints(original *NativeSourceSchedulerWork, visit func([]byte), visitSealed func(passCheckpoint)) NativeSourceSchedulerWork {
	take := func(field *[]byte) { visit(*field); *field = (*field)[:0] }
	takeSealed := func(p *passCheckpoint) { visitSealed(*p); p.raw = "" }
	match := func(p *NativeSourceMatchingPass) *NativeSourceMatchingPass {
		if p == nil {
			return nil
		}
		m := *p
		takeSealed(&m.Checkpoint)
		if m.Move != nil {
			move := *m.Move
			takeSealed(&move.BeforeCheckpoint)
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
		takeSealed(&next.Checkpoint)
		return &next
	}
	w := *original
	if w.Coastal != nil {
		w.Coastal = copyMapValue(w.Coastal)
		take(&w.Coastal.Checkpoint)
	}
	w.HumanSort = humanSort(w.HumanSort)
	w.HumanSortHistory = slices.Clone(w.HumanSortHistory)

	if w.Sort != nil {
		sort := *w.Sort
		cp := sort.Checkpoint.value()
		visitSealed(cp)
		sort.Checkpoint = sortCheckpoint{}
		if cp.present {
			sort.Checkpoint = emptySortCheckpoint
		}
		w.Sort = &sort
	}
	w.Matching = match(w.Matching)
	w.MatchingHistory = slices.Clone(w.MatchingHistory)
	return w
}
