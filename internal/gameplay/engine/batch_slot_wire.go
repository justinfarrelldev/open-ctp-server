package engine

import (
	"encoding/json"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

var batchSlotFields = batchFieldsFor(reflect.TypeFor[NativeSourceSchedulerSlot]())
var batchWorkFields = batchFieldsFor(reflect.TypeFor[NativeSourceSchedulerWork]())

// Walk in encoding/json's original struct order. Ordinary fields retain
// their full struct tags (including omission), and pass records retain their
// normal nested codecs. Only the containing object/array separators change
// between the canonical document and its sparse storage projection.
func batchSlotWire(slot *NativeSourceSchedulerSlot, journal *batchPassWireJournal) (stateparts.SlotWire, error) {
	return batchSlotWireFrom(slot, journal, priorSlotStorage{})
}

func batchSlotWireFrom(slot *NativeSourceSchedulerSlot, journal *batchPassWireJournal, prior priorSlotStorage) (stateparts.SlotWire, error) {
	w := slot.Work
	if w == nil || w.Matching == nil && len(w.MatchingHistory) == 0 && w.HumanSort == nil && len(w.HumanSortHistory) == 0 {
		raw, err := json.Marshal(slot)
		return stateparts.PlainSlot(raw), err
	}
	var before, after [][]byte
	var work []stateparts.SlotWorkField
	fields := &before
	v := reflect.ValueOf(slot).Elem()
	for _, f := range batchSlotFields {
		if f.name == "work" {
			var err error
			work, err = batchArchiveWork(w, journal, prior)
			if err != nil {
				return stateparts.SlotWire{}, err
			}
			fields = &after
			continue
		}
		obj, err := f.encode(v)
		if err != nil {
			return stateparts.SlotWire{}, err
		}
		if len(obj) > 2 {
			*fields = append(*fields, obj[1:len(obj)-1])
		}
	}
	return stateparts.ArchivedSlot(before, work, after), nil
}
func batchArchiveWork(w *NativeSourceSchedulerWork, journal *batchPassWireJournal, prior priorSlotStorage) ([]stateparts.SlotWorkField, error) {
	var fields []stateparts.SlotWorkField
	v := reflect.ValueOf(w).Elem()
	for _, f := range batchWorkFields {
		var records []stateparts.RecordWire
		field := v.Field(f.index)
		if f.name == "sort" {
			v, err := journal.sortField(w.Sort)
			if err != nil {
				return nil, err
			}
			if v != nil {
				fields = append(fields, stateparts.SlotWorkField{Sort: v})
				continue
			}
		}
		switch f.name {
		case "matching", "human_sort":
			if field.IsNil() {
				continue
			}
			row, err := marshalBatchPass(field, journal)
			if err != nil {
				return nil, err
			}
			records = []stateparts.RecordWire{row}
		case "matching_history", "human_sort_history":
			if field.Len() == 0 {
				continue
			}
			if journal != nil && journal.publication != nil {
				history, err := prior.encodeHistory(f.name, field)
				if err != nil {
					return nil, err
				}
				fields = append(fields, stateparts.SlotWorkField{Name: f.name, History: history})
				continue
			}
			records = make([]stateparts.RecordWire, field.Len())
			for i := range records {
				var err error
				records[i], err = marshalBatchPass(field.Index(i), journal)
				if err != nil {
					return nil, err
				}
			}
		default:
			obj, err := f.encode(v)
			if err != nil {
				return nil, err
			}
			if len(obj) > 2 {
				fields = append(fields, stateparts.SlotWorkField{Field: obj[1 : len(obj)-1]})
			}
			continue
		}
		fields = append(fields, stateparts.SlotWorkField{Name: f.name, Records: records})
	}
	return fields, nil
}

func marshalBatchPass(field reflect.Value, journal *batchPassWireJournal) (stateparts.RecordWire, error) {
	if h, ok := field.Interface().(*NativeSourceHumanSort); ok && journal != nil && journalHumanSort(h) {
		return journal.humanSortWire(h)
	}
	var raw []byte
	var err error
	if pass, ok := field.Interface().(*NativeSourceMatchingPass); ok {
		raw, err = journal.encode(pass)
	} else if archived, ok := field.Interface().(*ArchivedMatchingPass); ok && archived.wireSize() >= 0 {
		raw, err = journal.encode(archived.borrow())
	} else {
		raw, err = marshalMatchingArchiveEnvelope(field.Interface())
	}
	return stateparts.RecordWire{raw}, err
}

// The encoder sees the actual storage projection (including any first-writer
// transformation), not the potentially different typed copy used for reads.
func (prior priorSlotStorage) encodeHistory(name string, field reflect.Value) ([]stateparts.SlotPass, error) {
	history := make([]stateparts.SlotPass, field.Len())
	for i := range history {
		row := field.Index(i).Interface()
		if prior.slot != nil && prior.slot.Work != nil && sameArchivedRecord(row, prior.slot.Work, i) {
			if pass := prior.wire.HistoryPass(name, i); pass != (stateparts.SlotPass{}) {
				history[i] = pass
				continue
			}
		}
		if a, ok := row.(*ArchivedMatchingPass); ok && a.wireSize() >= 0 {
			row = a.borrow()
		}
		pass, err := stateparts.EncodeSlotPass(row)
		if err != nil {
			return nil, matchingArchiveWireError(err)
		}
		history[i] = pass
	}
	return history, nil
}

// These handles may be replaced by a writer, but the underlying retired
// records cannot be edited. A digest, generation or equal length isn't proof.
func sameArchivedRecord(row any, prior *NativeSourceSchedulerWork, i int) bool {
	switch a := row.(type) {
	case *ArchivedMatchingPass:
		if a == nil || a.record == nil || i >= len(prior.MatchingHistory) {
			return false
		}
		b := prior.MatchingHistory[i]
		return b != nil && a.record == b.record
	case *ArchivedHumanSort:
		if a == nil || a.wire == nil || i >= len(prior.HumanSortHistory) {
			return false
		}
		b := prior.HumanSortHistory[i]
		return b != nil && a.wire == b.wire
	}
	return false
}
