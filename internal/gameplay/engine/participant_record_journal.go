package engine

import (
	"reflect"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// Record collections are independently normalized State fields. A frozen wire
// is reusable only if the preceding input, normalized storage and owned read
// were identical, and this command supplied those exact values again.
func (f batchField) recordCollection() bool {
	t := f.wrapper.Field(0).Type
	return f.name != "tiles" && t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Struct
}

// Within an actor, keep immutable packed tile records. Replacing only dirty
// runs avoids cloning every nested inventory and environment. Never carry the
// slab history into the next transaction: published readers have no tiles here.
func (p *participantPublication) successorTiles(rows []Tile) []Tile {
	if p == nil || p.base == nil || len(rows) == 0 {
		return nil
	}
	prior := p.base.tiles
	if len(prior) != len(rows) || len(p.base.state.Tiles) != len(rows) || &prior[0] != &p.base.state.Tiles[0] {
		return nil
	}
	result := prior
	for i := 0; i < len(rows); {
		// Position is only an index: reordered identities take the full writer.
		if rows[i].ID != prior[i].ID {
			return nil
		}
		if sameGuardTile(rows[i], prior[i]) {
			i++
			continue
		}
		first := i
		i++
		for i < len(rows) && rows[i].ID == prior[i].ID && !sameGuardTile(rows[i], prior[i]) {
			i++
		}
		if !canCloneTileBatch(rows[first:i]) {
			return nil
		}
		if &result[0] == &prior[0] {
			result = slices.Clone(prior)
		}
		copy(result[first:i], cloneTileBatch(rows[first:i]))
	}
	return result
}

func (j *batchPassWireJournal) encodeStorageSlot(i int, slot *NativeSourceSchedulerSlot) (stateparts.SlotWire, error) {
	if j == nil || j.slotRecords == nil {
		return batchSlotWire(slot, j)
	}
	prior := j.publication.priorSlot(i)
	if record := prior.complete(slot); record != nil {
		// Keep the current Sort writer's independent publication budget/identity.
		if slot.Work != nil && slot.Work.Sort != nil {
			if _, err := j.sortField(slot.Work.Sort); err != nil {
				return stateparts.SlotWire{}, err
			}
		}
		j.slotRecords[i] = record
		return *record, nil
	}
	record, err := batchSlotWireFrom(slot, j, prior)
	if err == nil {
		j.slotRecords[i] = &record
	}
	return record, err
}

// The storage record was paired with this exact detached read at preparation
// or publication. Nothing here authorizes a database write or validation skip.
type priorSlotStorage struct {
	slot *NativeSourceSchedulerSlot
	wire *stateparts.SlotWire
}

func (p *participantPublication) priorSlot(i int) priorSlotStorage {
	if p == nil || p.base == nil || i >= len(p.base.slotRecords) || p.base.slotRecords[i] == nil {
		return priorSlotStorage{}
	}
	return priorSlotStorage{&p.base.state.NativeSourceTurn.Scheduler.Slots[i], p.base.slotRecords[i]}
}

func (s priorSlotStorage) complete(slot *NativeSourceSchedulerSlot) *stateparts.SlotWire {
	old := s.slot
	if old == nil {
		return nil
	}
	if slot.Work != nil && slot.Work.Sort != nil && (old.Work == nil || old.Work.Sort == nil || *old.Work.Sort != *slot.Work.Sort) {
		return nil
	}
	if !samePhysicalValue(reflect.ValueOf(slot), reflect.ValueOf(old)) {
		return nil
	}
	return s.wire
}

func (s *BatchStateSnapshot) sealSlotRecords(records []*stateparts.SlotWire, stored *NativeSourceTurnState) {
	if len(records) == 0 || s.state.NativeSourceTurn == nil || s.state.NativeSourceTurn.Scheduler == nil {
		return
	}
	local := s.state.NativeSourceTurn.Scheduler.Slots
	if len(local) != len(records) {
		return
	}
	for i := range records {
		if !samePhysicalValue(reflect.ValueOf(local[i]), reflect.ValueOf(stored.Scheduler.Slots[i])) {
			records[i] = nil
		}
	}
	s.slotRecords = records
}
