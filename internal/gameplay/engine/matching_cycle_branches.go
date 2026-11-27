package engine

import (
	"reflect"
	"slices"
)

// Lexical to a non-yielding ProcessMatches run: only the selected slot may
// change. Manual writers and the JSON codec need not agree on nil vs empty,
// so keep their detached idle images separately. Establish the fixed point
// from a real writer/codec round trip. No slot admission is cached here.
type matchingCycleBranches struct {
	selected              int
	before, writer, codec []NativeSourceSchedulerSlot
	ready, disabled       bool
	issuedRegistry        *NativeSourceSchedulerState
	issuedIdle            *NativeSourceSchedulerSlot
}

// Only the installing writer knows that these foreign rows came from one
// of its two detached containers. A registry from any other copier is cold.
func (b *matchingCycleBranches) idleImage(registry *NativeSourceSchedulerState) *NativeSourceSchedulerSlot {
	if b == nil || b.disabled || registry != b.issuedRegistry {
		return nil
	}
	return b.issuedIdle
}

func (b *matchingCycleBranches) issued(h *NativeSourceTurnState, idle []NativeSourceSchedulerSlot) *NativeSourceTurnState {
	b.issuedRegistry, b.issuedIdle = h.Scheduler, &idle[0]
	return h
}

func (b *matchingCycleBranches) canSplit(h *NativeSourceTurnState) bool {
	if b == nil || b.disabled || h == nil || h.Scheduler == nil {
		return false
	}
	n := len(h.Scheduler.Slots)
	if b.ready && len(b.codec) != n {
		b.disabled = true
		return false
	}
	return b.selected >= 0 && b.selected < n
}

// Present only the changed slot to the existing copier. The temporary
// envelope never enters validation or publication. Other turn fields still
// go through their ordinary copy/normalization functions.
func (b *matchingCycleBranches) selectedTurn(h *NativeSourceTurnState) *NativeSourceTurnState {
	turn := *h
	scheduler := *h.Scheduler
	scheduler.Slots = scheduler.Slots[b.selected : b.selected+1 : b.selected+1]
	turn.Scheduler = &scheduler
	return &turn
}

// Exclude the changing slot from retained images, which can otherwise keep
// large obsolete checkpoints alive until the run ends.
func (b *matchingCycleBranches) idle(slots []NativeSourceSchedulerSlot) []NativeSourceSchedulerSlot {
	idle := slices.Clone(slots)
	idle[b.selected] = NativeSourceSchedulerSlot{}
	return idle
}

func (b *matchingCycleBranches) install(h *NativeSourceTurnState, idle []NativeSourceSchedulerSlot) *NativeSourceTurnState {
	slots := slices.Clone(idle)
	slots[b.selected] = h.Scheduler.Slots[0]
	h.Scheduler.Slots = slots
	return b.issued(h, idle)
}

func (b *matchingCycleBranches) writerTurn(h *NativeSourceTurnState) *NativeSourceTurnState {
	if !b.canSplit(h) {
		return cloneNativeSourceTurn(h)
	}
	if b.ready {
		return b.install(cloneNativeSourceTurn(b.selectedTurn(h)), b.writer)
	}
	b.before = b.idle(h.Scheduler.Slots)
	w := privateEventWriterSelecting(h, b.selected)
	b.writer = b.idle(w.Scheduler.Slots)
	return b.issued(w, b.writer)
}

func (b *matchingCycleBranches) renewTurn(h *NativeSourceTurnState) (*NativeSourceTurnState, error) {
	if !b.canSplit(h) {
		return copyOwnedSourceTurnFields(h)
	}
	if b.ready {
		c, err := copyOwnedSourceTurnFields(b.selectedTurn(h))
		if err != nil {
			return copyOwnedSourceTurnFields(h)
		}
		return b.install(c, b.codec), nil
	}
	c, err := copyOwnedSourceTurnFields(h)
	if err != nil {
		return nil, err
	}
	if len(b.before) != len(c.Scheduler.Slots) {
		b.disabled = true
		return c, nil
	}
	for i := range b.before {
		if i != b.selected && !reflect.DeepEqual(b.before[i], c.Scheduler.Slots[i]) {
			b.disabled = true
			return c, nil
		}
	}
	b.codec = b.idle(c.Scheduler.Slots)
	b.before = nil
	b.ready = true
	return b.issued(c, b.codec), nil
}
