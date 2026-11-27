package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

// ArchivedMatchingPass is a replaceable handle to a retired pass. The record
// is private: validators can inspect it, whereas callers of Read own the
// returned graph. Retiring a pass does not validate its live scheduler links.
type ArchivedMatchingPass struct {
	record *matchingPassRecord
	// A writer can change capacity but preserve bytes. Its handle remembers
	// the exact restored codec image without a cycle between records.
	codecOrigin *matchingPassRecord
}
type matchingHistory []*ArchivedMatchingPass

// rows is for lexical read-only validators. No returned pointer may cross a
// policy boundary or be installed in an active writer.
func (h matchingHistory) rows() []*NativeSourceMatchingPass {
	if h == nil {
		return nil
	}
	rows := make([]*NativeSourceMatchingPass, len(h))
	for i, p := range h {
		rows[i] = p.borrow()
	}
	return rows
}

// matchingPasses includes the live pass even when nil, as required by the
// history validators' null and chronology checks.
func (w *NativeSourceSchedulerWork) matchingPasses() []*NativeSourceMatchingPass {
	rows := make([]*NativeSourceMatchingPass, len(w.MatchingHistory)+1)
	for i, h := range w.MatchingHistory {
		rows[i] = h.borrow()
	}
	rows[len(rows)-1] = w.Matching
	return rows
}
func (h matchingHistory) cloneWriter() matchingHistory {
	if h == nil {
		return nil
	}
	out := make(matchingHistory, len(h))
	for i, p := range h {
		if p != nil {
			if p.record != nil && p.record.writer != nil {
				out[i] = &ArchivedMatchingPass{record: p.record.writer}
				if p.record.writerReturnsToOrigin {
					out[i].codecOrigin = p.record
				}
			} else {
				v := *p
				out[i] = &v
			}
		}
	}
	return out
}

type matchingPassRecord struct {
	writer                *matchingPassRecord // first writer projection, if storage changes
	writerReturnsToOrigin bool
	codecFixed            bool
	row                   *NativeSourceMatchingPass
	wire                  string
	size                  int
}

// The retirement writer has historically applied this typed projection,
// not a JSON round trip (notably for empty []byte and receipt step slices).
func archiveMatchingWriter(p *NativeSourceMatchingPass) *ArchivedMatchingPass {
	if p == nil {
		return nil
	}
	return sealMatchingPass(cloneNativeSourceMatchingPass(p))
}

// owned belongs exclusively to this record. Encoding is optional: it must not
// move a later wire failure ahead of an unrelated validator or decoder error.
func sealMatchingPass(owned *NativeSourceMatchingPass) *ArchivedMatchingPass {
	r := &matchingPassRecord{row: owned, size: -1}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(owned); err == nil {
		r.wire = strings.TrimSuffix(buf.String(), "\n")
		r.size = len(r.wire) + 5*(strings.Count(r.wire, "<")+strings.Count(r.wire, ">")+strings.Count(r.wire, "&"))
		// Nested decoder bounds see HTML-escaped bytes. An error here only
		// declines reuse; it is reported at the ordinary codec boundary.
		var decoded NativeSourceMatchingPass
		wire, err := json.Marshal(json.RawMessage(r.wire))
		if err == nil && json.Unmarshal(wire, &decoded) == nil {
			r.codecFixed = sameActorStorage(reflect.ValueOf(owned), reflect.ValueOf(&decoded))
		}
	}
	return &ArchivedMatchingPass{record: r}
}
func (a ArchivedMatchingPass) MarshalJSON() ([]byte, error) {
	if a.record == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	if a.record.wire != "" {
		return []byte(a.record.wire), nil
	}
	return json.Marshal(a.record.row)
}

// encoding/json adds a wrapper for the archive handle that was not present
// when history held plain rows. Keep errors from nested row codecs intact;
// a missing record is an error of the handle itself, not of the original row.
func matchingArchiveWireError(err error) error {
	if e, ok := err.(*json.MarshalerError); ok && e.Type == reflect.TypeFor[*ArchivedMatchingPass]() && e.Err != ErrNativeSourceFrameUnavailable {
		return e.Err
	}
	return err
}

func marshalMatchingArchiveEnvelope(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	return raw, matchingArchiveWireError(err)
}

func (a *ArchivedMatchingPass) UnmarshalJSON(raw []byte) error {
	var row NativeSourceMatchingPass
	if err := json.Unmarshal(raw, &row); err != nil {
		return err
	}
	*a = *archiveMatchingRaw(&row)
	return nil
}

// archiveMatchingRaw takes ownership of an unprojected row. Only the first
// manual writer should materialize its historical nil/empty/capacity changes.
func archiveMatchingRaw(row *NativeSourceMatchingPass) *ArchivedMatchingPass {
	a := sealMatchingPass(row)
	projected := cloneNativeSourceMatchingPass(row)
	if !sameActorStorage(reflect.ValueOf(row), reflect.ValueOf(projected)) {
		writer := sealMatchingPass(projected).record
		a.record.writer = writer
		a.record.writerReturnsToOrigin = a.record.codecFixed && writer.wire == a.record.wire
	}
	return a
}

// Read detaches the typed writer image; do not normalize it a second time.
func (a *ArchivedMatchingPass) Read() (*NativeSourceMatchingPass, error) {
	if a == nil {
		return nil, nil
	}
	if a.record == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return copyMatchingStorage(a.record.row), nil
}

func copyMatchingStorage(p *NativeSourceMatchingPass) *NativeSourceMatchingPass {
	n := cloneNativeSourceMatchingPass(p)
	if m := p.Move; m != nil {
		n.Move.Steps = matchingSlice(m.Steps)
	}
	if m := p.ClearOnly; m != nil {
		n.ClearOnly.BeforeCheckpoint = matchingSlice(m.BeforeCheckpoint)
	}
	if m := p.Paired; m != nil {
		n.Paired.FirstCheckpoint = matchingSlice(m.FirstCheckpoint)
	}
	if m := p.NoActionTail; m != nil {
		n.NoActionTail.BeforeCheckpoint = matchingSlice(m.BeforeCheckpoint)
		n.NoActionTail.PhysicalCheckpoint = matchingSlice(m.PhysicalCheckpoint)
		n.NoActionTail.TaskIDs = matchingSlice(m.TaskIDs)
	}
	if m := p.Batch; m != nil {
		n.Batch.First = matchingSlice(m.First)
		n.Batch.Offers = matchingSlice(m.Offers)
	}
	if m := p.Completion; m != nil {
		n.Completion.RemovedSquadIDs = matchingSlice(m.RemovedSquadIDs)
		n.Completion.TaskIDs = matchingSlice(m.TaskIDs)
	}
	if m := p.RuinFollowup; m != nil {
		n.RuinFollowup.Bids = matchingSlice(m.Bids)
		n.RuinFollowup.ClassInput.TypeIDs = matchingSlice(m.ClassInput.TypeIDs)
	}
	return n
}

// All receipt slices contain only scalar data. Preserve spare elements as
// well as capacity; slices.Clone may round capacity up.
func matchingSlice[T any](s []T) []T {
	if s == nil {
		return nil
	}
	return slices.Clone(s[:cap(s)])[:len(s):cap(s)]
}

func (a *ArchivedMatchingPass) borrow() *NativeSourceMatchingPass {
	if a == nil || a.record == nil {
		return nil
	}
	return a.record.row
}
func (a *ArchivedMatchingPass) wireSize() int {
	if a == nil {
		return 4
	}
	if a.record == nil {
		return -1
	}
	return a.record.size
}
