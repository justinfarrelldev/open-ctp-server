package engine

import (
	"bytes"
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
)

// BatchSnapshotSequence retains matching rows and HumanSort checkpoint fragments
// for one actor transaction.
// It carries no validation result and never retains a caller's mutable graph.
// Its zero value is ready for use by one synchronous command writer.
type BatchSnapshotSequence struct {
	rules     *batchRulesWire
	matching  map[string]matchingWireRow
	humanSort map[passCheckpoint][]byte
}

func (s *BatchSnapshotSequence) Prepare(state State) (*BatchStateSnapshot, error) {
	return s.prepare(state, nil)
}

func (s *BatchSnapshotSequence) prepare(state State, writes *participantPublication) (*BatchStateSnapshot, error) {
	j := newBatchPassWireJournal(s.matching)
	j.publication = writes
	j.previousHumanSort = s.humanSort
	j.rules = s.rules
	snapshot, err := prepareBatchStateSnapshot(state, j)
	if err == nil {
		s.rules = j.rules
		s.matching = j.next
		s.humanSort = j.humanSort
	}
	return snapshot, err
}

type matchingWireRow struct {
	checkpoint, before passCheckpoint
	remainder, wire    []byte
}
type batchPassWireJournal struct {
	slotRecords                  []*stateparts.SlotWire
	sorts                        sortFields
	sortBytes                    int
	publication                  *participantPublication
	rules                        *batchRulesWire
	previous, next               map[string]matchingWireRow
	previousHumanSort, humanSort map[passCheckpoint][]byte
	humanSortBytes               int
}

func newBatchPassWireJournal(previous map[string]matchingWireRow) *batchPassWireJournal {
	return &batchPassWireJournal{previous: previous, next: make(map[string]matchingWireRow)}
}

// The digest only locates a candidate. Compare the exact immutable binary
// checkpoints and encode *all* remaining fields with their normal codecs.
// The two checkpoint keys are non-omitted and their base64 codec cannot fail;
// substituting null there cannot hide any other field's encoding failure.
func (j *batchPassWireJournal) encode(p *NativeSourceMatchingPass) ([]byte, error) {
	if j == nil || p == nil {
		return json.Marshal(p)
	}
	shadow := *p
	row := matchingWireRow{checkpoint: p.Checkpoint}
	shadow.Checkpoint = passCheckpoint{}
	if p.Move != nil {
		move := *p.Move
		row.before = move.BeforeCheckpoint
		move.BeforeCheckpoint = passCheckpoint{}
		shadow.Move = &move
	}
	var err error
	row.remainder, err = json.Marshal(&shadow)
	if err != nil {
		return nil, err
	}
	if old, ok := j.previous[p.Digest]; ok && row.checkpoint == old.checkpoint && row.before == old.before && bytes.Equal(row.remainder, old.remainder) {
		j.next[p.Digest] = old
		return old.wire, nil
	}
	row.wire, err = json.Marshal(p)
	if err == nil {
		j.next[p.Digest] = row
	}
	return row.wire, err
}
