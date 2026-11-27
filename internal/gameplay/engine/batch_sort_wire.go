package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"

// Key the complete scalar header and the checkpoint's allocation identity,
// not the digest, slot number, or command. No payload hash/scan on a hit.
type sortFields map[NativeSourceMatchSort]*stateparts.SlotSort

const sortFieldWireBudget = 4 << 20

func (j *batchPassWireJournal) sortField(s *NativeSourceMatchSort) (*stateparts.SlotSort, error) {
	if j == nil || j.publication == nil || s == nil || len(s.Checkpoint.value().raw) < 4096 {
		return nil, nil
	}
	if v := j.sorts[*s]; v != nil {
		return v, nil
	}
	var v *stateparts.SlotSort
	if base := j.publication.base; base != nil {
		v = base.sorts[*s]
	}
	if v == nil {
		var err error
		v, err = stateparts.EncodeSlotSort(s)
		if err != nil {
			return nil, err
		}
	}
	if v.Size() <= sortFieldWireBudget-j.sortBytes {
		if j.sorts == nil {
			j.sorts = make(sortFields)
		}
		j.sorts[*s] = v
		j.sortBytes += v.Size()
	}
	return v, nil
}
