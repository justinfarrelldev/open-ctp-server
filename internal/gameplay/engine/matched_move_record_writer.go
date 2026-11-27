package engine

import (
	"context"
	"reflect"
	"slices"
)

// Lexical to MoveOrder -> MoveArmy in a detached trial. input and codec are the
// actual two sides of the first fork. writer is the entered MoveArmy rollback
// root. Neither sibling may mutate any scheduler field except Matching.Move.
type matchedMoveRecordWriter struct {
	selected             int
	input, codec, writer *NativeSourceSchedulerState
}

func (b matchedMoveRecordWriter) withMove(s *NativeSourceSchedulerState, move *NativeSourceMatchedMove) *NativeSourceSchedulerState {
	next := *s
	next.Slots = slices.Clone(s.Slots)
	slot := &next.Slots[b.selected]
	w := *slot.Work
	pass := *w.Matching
	pass.Move = move
	w.Matching = &pass
	slot.Work = &w
	return &next
}

// Match the codec input, not just its output: manual writers can normalize
// nested nil slices. Changed representations must use the ordinary codec.
func (b matchedMoveRecordWriter) renew(trial *nativeSourceResolutionSession) bool {
	h := trial.state.NativeSourceTurn
	if trial.ctx != context.Background() || b.input == nil || b.writer != h.Scheduler || b.selected < 0 || b.selected >= len(b.input.Slots) || b.input.Slots[b.selected].Work == nil || b.input.Slots[b.selected].Work.Matching == nil {
		return false
	}
	// A codec fork must reproduce the full observable slice header. A
	// decoder with spare slot storage is not this record fork's input.
	if cap(b.codec.Slots) != len(b.codec.Slots) {
		return false
	}
	if !samePhysicalValue(reflect.ValueOf(b.withMove(b.input, nil)), reflect.ValueOf(b.withMove(b.writer, nil))) {
		return false
	}
	w := b.writer.Slots[b.selected].Work
	fits, err := schedulerWorkFitsWireBound(w, maxNativeSchedulerWorkBytes)
	if err != nil || !fits {
		return false
	}
	move, handled, err := copyOwnedWorkLeaf(reflect.ValueOf(w.Matching.Move))
	if err != nil || !handled {
		return false
	}
	header := *h
	header.Scheduler = nil
	next, err := copyOwnedSourceTurnFields(&header)
	if err != nil {
		return false
	}
	next.Scheduler = b.withMove(b.codec, move.Interface().(*NativeSourceMatchedMove))
	next.Scheduler.Slots = slices.Clip(next.Scheduler.Slots)
	trial.state.NativeSourceTurn = next
	return true
}

// After MoveArmy, the unchanged fields have exactly the same manual writer
// image as after MoveOrder. Only the newly extended move receipt is rewritten.
func (b matchedMoveRecordWriter) writeTurn(h *NativeSourceTurnState) *NativeSourceTurnState {
	next := cloneSourceTurnWithoutScheduler(h)
	next.Scheduler = b.withMove(b.writer, cloneNativeSourceMatchedMove(h.Scheduler.Slots[b.selected].Work.Matching.Move))
	return next
}
