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
			work, err = batchArchiveWork(w, journal)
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
func batchArchiveWork(w *NativeSourceSchedulerWork, journal *batchPassWireJournal) ([]stateparts.SlotWorkField, error) {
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
