package stateparts

import (
	"bytes"
	"encoding/json"
	"slices"
)

// storedSlot owns both the reader image and its sparse SQL records. Neither
// view refers to the rest of the source turn or to mutable encoder inputs.
type storedSlot struct {
	wire, envelope []byte // wire contains depth probes at frozen pass insertion sites
	inserts        []passInsert
	history        [len(passFamilies)][]SlotPass
	size           int
	position       int
	members        []string
	rows           [len(passFamilies)][]json.RawMessage
	sort           sortShellSpan
	valid, repair  bool
}
type storedScheduler struct {
	prefix, suffix, header []byte
	slots                  []*storedSlot
	size                   int
	valid, repair          bool
}

func (s SlotWire) seal(i int) *storedSlot {
	if s.stored != nil {
		return s.stored
	}
	v := &storedSlot{sort: s.sortShell, history: s.history, size: s.size, position: i} // root object, turn, scheduler, slots array
	b := make([]byte, 0, s.size+8)
	b = append(b, "[[[["...)
	offset := make([]int, len(s.wire)+1)
	for i, p := range s.wire {
		offset[i] = len(b)
		b = append(b, p...)
	}
	offset[len(s.wire)] = len(b)
	b = append(b, "]]]]"...)
	v.wire = b[4 : len(b)-4 : len(b)-4]
	v.valid = json.Valid(b) && json.Valid(v.wire)
	v.repair = bytes.Contains(v.wire, []byte(`\ufffd`))
	for _, insert := range s.inserts {
		pass := insert.pass.data
		v.inserts = append(v.inserts, passInsert{offset[insert.at] - 4, insert.pass})
		v.size += len(pass.raw) - len(pass.probe)
		v.valid = v.valid && pass.valid
		v.repair = v.repair || pass.repair
	}
	if s.shell == nil {
		v.members = []string{slotMember(i)}
		return v
	}
	env := make([]byte, 1, s.shellSize+32)
	env[0] = '['
	for _, p := range s.shell {
		env = append(env, p...)
	}
	for f, idx := range s.rows {
		for j, span := range idx {
			row := b[offset[span.first]:offset[span.end]:offset[span.end]]
			if j < len(v.history[f]) {
				row = v.history[f][j].data.raw
			}
			v.rows[f] = append(v.rows[f], row)
		}
	}
	v.members = appendArchiveKeys(nil, i, v.rows)
	v.envelope = finishArchiveEnvelope(env, v.rows, s.current)
	return v
}
func (s *slotEncoding) store() *storedScheduler {
	field := s.field
	v := &storedScheduler{header: s.header, prefix: append(slices.Clone(field[:s.offset]), '['), suffix: append([]byte{']'}, field[s.offset+len("null"):]...), repair: bytes.Contains(field, []byte(`\ufffd`)), slots: make([]*storedSlot, len(s.slots))}
	header := append([]byte{'{'}, field...)
	depth, _ := containerDepth(field[:s.offset], 1)
	v.valid = json.Valid(append(header, '}')) && bytes.HasPrefix(field[s.offset:], []byte("null")) && depth == 3
	v.size = len(v.prefix) + len(v.suffix)
	for i, x := range s.slots {
		r := x.seal(i)
		v.slots[i] = r
		v.size += r.size
		if i > 0 {
			v.size++
		}
		v.valid = v.valid && r.valid
		v.repair = v.repair || r.repair
	}
	return v
}

// Return final and maximum container depth in valid JSON or its prefix. A
// marker inside a quoted string cannot supply a splice depth.
func containerDepth(prefix []byte, depth int) (int, int) {
	peak := depth
	quoted := false
	for i := 0; i < len(prefix); i++ {
		b := prefix[i]
		if quoted {
			switch b {
			case '\\':
				i++
			case '"':
				quoted = false
			}
			continue
		}
		switch b {
		case '"':
			quoted = true
		case '[', '{':
			depth++
			peak = max(peak, depth)
		case ']', '}':
			depth--
		}
	}
	if quoted {
		return -1, peak
	}
	return depth, peak
}

func (s *storedScheduler) appendTo(b []byte) []byte {
	b = append(b, s.prefix...)
	for i, r := range s.slots {
		if i > 0 {
			b = append(b, ',')
		}
		pos := 0
		for _, insert := range r.inserts {
			b = append(b, r.wire[pos:insert.at]...)
			p := insert.pass.data
			b = append(b, p.raw...)
			pos = insert.at + len(p.probe)
		}
		b = append(b, r.wire[pos:]...)
	}
	return append(b, s.suffix...)
}

// StorageSlot returns opaque immutable storage, never a gameplay admission.
func (w *World) StorageSlot(i int) (SlotWire, bool) {
	if w.scheduler == nil || i < 0 || i >= len(w.scheduler.slots) {
		return SlotWire{}, false
	}
	s := w.scheduler.slots[i]
	return SlotWire{stored: s}, true
}
