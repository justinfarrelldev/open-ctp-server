package engine

import "reflect"

// A private snapshot can share the result of a successful Work copy with
// another private snapshot. This is not an admission for a mutable ReadOwned,
// a scheduler callback, or the different manual storage writer. Keep only the
// local result and escaped input sizes, not the producer's rows or handles.
// The Work codec copies exactly len(MatchingHistory) elements; its result may
// have a different typed projection from the original retired records.
type batchWorkImage struct {
	local   *NativeSourceSchedulerWork
	history []int
}

// A replacement row contributes its exact escaped size to Work's wire
// bound. On a size-preserving change run the actual typed history copier;
// never infer the replacement's contents or storage layout from that size.
func (r *batchWorkImage) successor(input *NativeSourceSchedulerWork) *batchWorkImage {
	if r == nil || input == nil || (r.history == nil) != (input.MatchingHistory == nil) || len(r.history) != len(input.MatchingHistory) {
		return nil
	}
	changed := false
	for i, h := range input.MatchingHistory {
		prior := r.history[i]
		previous := r.local.MatchingHistory[i]
		if h == nil {
			if previous != nil {
				return nil
			}
			continue
		}
		if previous == nil || h.borrow() == nil || !h.borrow().Checkpoint.present || h.wireSize() < 0 || h.wireSize() != prior {
			return nil
		}
		if previous.record != h.record || !h.record.typedFixed {
			changed = true
		}
	}
	if !sameWorkOutsideMatchingHistory(input, r.local) {
		return nil
	}
	if !changed {
		return r
	}
	out, ok, err := copyOwnedWorkLeaf(reflect.ValueOf(input.MatchingHistory))
	if !ok || err != nil {
		return nil
	}
	next := *r.local
	next.MatchingHistory = out.Interface().(matchingHistory)
	return snapshotWorkImage(input, &next)
}
func sameWorkOutsideMatchingHistory(input, local *NativeSourceSchedulerWork) bool {
	a, b := *input, *local
	a.MatchingHistory = nil
	b.MatchingHistory = nil
	return sameActorStorage(reflect.ValueOf(a), reflect.ValueOf(b))
}
func newBatchWorkImage(src, dst *NativeSourceSchedulerWork) *batchWorkImage {
	if !sameWorkOutsideMatchingHistory(src, dst) {
		return nil
	}
	return snapshotWorkImage(src, dst)
}
func snapshotWorkImage(src, dst *NativeSourceSchedulerWork) *batchWorkImage {
	r := &batchWorkImage{local: dst}
	if src.MatchingHistory != nil {
		r.history = make([]int, len(src.MatchingHistory))
		for i, h := range src.MatchingHistory {
			r.history[i] = h.wireSize()
		}
	}
	return r
}

// Restrict interception to the participant's local copy. If the typed turn
// copier declines, its ordinary full marshal/decode still determines error
// order and storage, and none of the speculative images is retained.
func (s *BatchStateSnapshot) copyLocalState(input State, p *participantPublication) (State, error) {
	h := input.NativeSourceTurn
	if p == nil || h == nil || h.Scheduler == nil || len(h.Scheduler.Slots) != 32 {
		return copyAndNormalizeState(input)
	}
	// Bind by the actual input address. Repeated pointers do not identify a
	// unique slot; leave them to the ordinary independent copier.
	slots := h.Scheduler.Slots
	indices := make(map[*NativeSourceSchedulerWork]int, len(slots))
	for i, slot := range slots {
		if slot.Work != nil {
			if _, seen := indices[slot.Work]; seen {
				indices[slot.Work] = -1
			} else {
				indices[slot.Work] = i
			}
		}
	}
	images := make([]*batchWorkImage, len(slots))
	goals := newSnapshotGoalCopies(slots, p.base)
	turn := newSourceTurnCopier(func(v reflect.Value) (reflect.Value, bool, error) {
		src := v.Interface().(*NativeSourceSchedulerWork)
		i, ok := indices[src]
		if !ok || i < 0 {
			return copyOwnedSchedulerWork(v)
		}
		if p.base != nil && len(p.base.workImages) == len(images) {
			r := p.base.workImages[i]
			if next := r.successor(src); next != nil {
				images[i] = next
				return reflect.ValueOf(next.local), true, nil
			}
		}
		out, handled, err := copyOwnedSchedulerWork(v)
		if handled && err == nil {
			images[i] = newBatchWorkImage(src, out.Interface().(*NativeSourceSchedulerWork))
		}
		return out, handled, err
	}, goals.copy)
	copier := newStateCopierWithTurn(func(v reflect.Value) (reflect.Value, bool, error) {
		out, ok, err := copySchedulerTurnUsing(v, turn)
		if ok && err == nil {
			s.workImages = images
			s.goalImages = goals.next
		}
		return out, ok, err
	})
	return copyAndNormalizeUsing(input, copier)
}
