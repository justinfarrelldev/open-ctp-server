package engine

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

var humanSortFields = batchFieldsFor(reflect.TypeFor[NativeSourceHumanSort]())

// Charge both the retained immutable binary key and the emitted field. A
// failed prepare discards the pending generation; neither map is published.
const humanSortJournalBudget = 2 << 20

// Tiny payloads cost less as an ordinary row; one large checkpoint must fit
// as both its exact binary key and its quoted base64 field.
func journalHumanSort(h *NativeSourceHumanSort) bool {
	return h != nil && len(h.Checkpoint.raw) >= 4<<10 && len(h.Checkpoint.raw) <= humanSortJournalBudget/3
}

func (j *batchPassWireJournal) humanSortWire(h *NativeSourceHumanSort) (stateparts.RecordWire, error) {
	row := stateparts.RecordWire{[]byte("{")}
	v := reflect.ValueOf(h).Elem()
	for _, f := range humanSortFields {
		var field []byte
		if f.name == "checkpoint" {
			field = j.humanSort[h.Checkpoint]
			if field == nil {
				field = j.previousHumanSort[h.Checkpoint]
			}
		}
		if field == nil {
			raw, err := f.encode(v)
			if err != nil {
				return nil, err
			}
			if len(raw) == 2 {
				continue
			}
			field = raw[1 : len(raw)-1]
		}
		if f.name == "checkpoint" && j.humanSort[h.Checkpoint] == nil {
			cost := len(h.Checkpoint.raw) + cap(field) + 1
			if cost <= humanSortJournalBudget-j.humanSortBytes {
				if j.humanSort == nil {
					j.humanSort = make(map[passCheckpoint][]byte)
				}
				j.humanSort[h.Checkpoint] = field
				j.humanSortBytes += cost
			}
		}
		if len(row) > 1 {
			row = append(row, []byte(","))
		}
		row = append(row, field)
	}
	return append(row, []byte("}")), nil
}
