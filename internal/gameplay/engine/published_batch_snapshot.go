package engine

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// PublishedBatchSnapshot pairs a private normalized graph with the exact world
// encoded for Flush. It does not retain the producer or its deferred encoders.
// A database publication check, not this value, admits cross-transaction reuse.
type PublishedBatchSnapshot struct {
	workImages  []*batchWorkImage
	slotRecords []*stateparts.SlotWire
	sorts       sortFields
	state       State
	world       stateparts.World
	sections    map[string]*stateparts.Section
}

// Equal inputs to the owned copier have identical private reads. Reuse those
// fields (especially scheduler histories); only copy fields actually changed
// by storage preparation. Normalization is field-local; passing the changes
// through the State copier (not copying individual slices) preserves JSON tags.
func batchPublicationState(input, normalized, local State, p *participantPublication, sections map[string]*stateparts.Section) *State {
	var changed State
	before, after, delta := reflect.ValueOf(input), reflect.ValueOf(normalized), reflect.ValueOf(&changed).Elem()
	var indices []int
	for _, f := range batchFields {
		if sec := sections[f.name]; sec != nil {
			if sec == p.inherited(f.name) {
				continue
			}
			// A freshly encoded field may have a different local JSON clone (for
			// example, a nil raw message). Do not carry its identity across that copy.
			localField := reflect.ValueOf(local).Field(f.index)
			if !samePhysicalValue(localField, after.Field(f.index)) || f.recordCollection() && !samePhysicalValue(before.Field(f.index), localField) {
				delete(sections, f.name)
			}
		}
		// Tiles already have private packed storage and are copied on every read.
		if f.name == "tiles" || reflect.DeepEqual(before.Field(f.index).Interface(), after.Field(f.index).Interface()) {
			continue
		}
		delta.Field(f.index).Set(after.Field(f.index))
		indices = append(indices, f.index)
	}
	local.Tiles = normalized.Tiles
	if len(indices) != 0 {
		owned, err := copyAndNormalizeState(changed)
		if err != nil { // The bytes are storable, but cannot supply a typed read.
			return nil
		}
		target, source := reflect.ValueOf(&local).Elem(), reflect.ValueOf(owned)
		for _, i := range indices {
			target.Field(i).Set(source.Field(i))
		}
	}
	return &local
}

func (s *BatchStateSnapshot) PublicationWorld() (*stateparts.World, *PublishedBatchSnapshot, error) {
	return s.PublicationWorldFrom(nil)
}

// PublicationWorldFrom considers only the immutable indexed writer paired
// with a committed typed frontier. A miss takes ordinary full encoding.
func (s *BatchStateSnapshot) PublicationWorldFrom(base *BatchStateSnapshot) (*stateparts.World, *PublishedBatchSnapshot, error) {
	world, err := s.storageWorld(base)
	if err != nil {
		return nil, nil, err
	}
	// Only the final producer may mint a typed publication, never a reader
	// of an arbitrary (even decodable) document.
	if s.publicationState == nil {
		return world, nil, nil
	}
	// Repair can collapse two distinct identities into one. The encoder may
	// still store those bytes; only the cold decoder can admit them.
	if world.HasUTF8RepairEscape() || !world.ValidJSON() {
		return world, nil, nil
	}
	// Restore validates the stored member order, not the producer's input order.
	// Admit the private storage graph only at publication; local reads keep
	// their existing input-clone semantics even if restore would fail.
	if !s.publicationAlreadyAdmitted() {
		if err := ValidateState(*s.publicationState); err != nil {
			return world, nil, nil
		}
	}
	return world, &PublishedBatchSnapshot{workImages: s.publishedWorkImages(), slotRecords: s.publishedSlotRecords(world), state: *s.publicationState, world: *world, sections: s.sections, sorts: s.sorts}, nil
}

func (s *BatchStateSnapshot) publicationAlreadyAdmitted() bool {
	return s.validated != nil && s.publicationState != nil && sameValidationWorld(*s.validated, *s.publicationState)
}

// Do not pin an additional local Work graph across a database handoff.
func (s *BatchStateSnapshot) publishedWorkImages() []*batchWorkImage {
	h := s.publicationState.NativeSourceTurn
	if len(s.workImages) == 0 || h == nil || h.Scheduler == nil || len(h.Scheduler.Slots) != len(s.workImages) {
		return nil
	}
	out := make([]*batchWorkImage, len(s.workImages))
	for i, r := range s.workImages {
		w := h.Scheduler.Slots[i].Work
		if r == nil || w == nil {
			continue
		}
		if w == r.local {
			out[i] = r
			continue
		}
		if sameActorStorage(reflect.ValueOf(w), reflect.ValueOf(r.local)) {
			out[i] = &batchWorkImage{local: w, history: r.history}
		}
	}
	return out
}

// Keep only the independent storage records from the published World, never
// the transient producer, a validation receipt, or its fragment buffers.
func (s *BatchStateSnapshot) publishedSlotRecords(world *stateparts.World) []*stateparts.SlotWire {
	if len(s.slotRecords) == 0 {
		return nil
	}
	h := s.publicationState.NativeSourceTurn
	if h == nil || h.Scheduler == nil || len(h.Scheduler.Slots) != len(s.slotRecords) {
		return nil
	}
	prior := s.state.NativeSourceTurn.Scheduler.Slots
	records := make([]*stateparts.SlotWire, len(prior))
	for i, r := range s.slotRecords {
		if r == nil {
			continue
		}
		if &prior[i] != &h.Scheduler.Slots[i] && !samePhysicalValue(reflect.ValueOf(prior[i]), reflect.ValueOf(h.Scheduler.Slots[i])) {
			continue
		}
		if stored, ok := world.StorageSlot(i); ok {
			records[i] = &stored
		}
	}
	return records
}

func (p *PublishedBatchSnapshot) Frontier() *BatchStateSnapshot {
	if p == nil || p.world.Size() == 0 {
		return nil
	}
	// PublicationWorldFrom validated this immutable storage representation,
	// not the producer's potentially different local codec image.
	frontier := &BatchStateSnapshot{workImages: p.workImages, slotRecords: p.slotRecords, state: p.state, published: &p.world, sections: p.sections, sorts: p.sorts}
	frontier.validated = &p.state
	return frontier
}
