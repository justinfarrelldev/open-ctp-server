package stateparts

import (
	"bytes"
	"encoding/json"
	"slices"
)

// storedSlot owns both the reader image and its sparse SQL records. Neither
// view refers to the rest of the source turn or to mutable encoder inputs.
type storedSlot struct {
	wire, envelope []byte
	rows           [len(passFamilies)][]json.RawMessage
	sort           sortShellSpan
	valid, repair  bool
}
type storedScheduler struct {
	prefix, suffix []byte
	slots          []*storedSlot
	size           int
	valid, repair  bool
}

func (s SlotWire) seal() *storedSlot {
	if s.stored != nil {
		return s.stored
	}
	v := &storedSlot{sort: s.sortShell} // root object, turn, scheduler, slots array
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
	if s.shell == nil {
		return v
	}
	env := make([]byte, 1, s.shellSize+32)
	env[0] = '['
	for _, p := range s.shell {
		env = append(env, p...)
	}
	for f, idx := range s.rows {
		for _, span := range idx {
			v.rows[f] = append(v.rows[f], b[offset[span.first]:offset[span.end]:offset[span.end]])
		}
	}
	v.envelope = finishArchiveEnvelope(env, v.rows, s.current)
	return v
}
func (s *storedSlot) addRows(w *World, i int, keys []string) []string {
	if s.envelope == nil {
		k := slotMember(i)
		w.schedulerRows[Key{sourceTurnSection, k}] = Value{JSON: s.wire}
		return append(keys, k)
	}
	k := archiveSlotKey(i)
	if s.sort.id != nil {
		if w.sortShells == nil {
			w.sortShells = map[Key]sortShellSpan{}
		}
		w.sortShells[Key{sourceTurnSection, k}] = s.sort
	}
	return indexArchiveRows(w.schedulerRows, i, keys, s.envelope, s.rows)
}
func (s *slotEncoding) store(w *World, field []byte) *storedScheduler {
	v := &storedScheduler{prefix: append(slices.Clone(field[:s.offset]), '['), suffix: append([]byte{']'}, field[s.offset+len("null"):]...), repair: bytes.Contains(field, []byte(`\ufffd`))}
	header := append([]byte{'{'}, field...)
	v.valid = json.Valid(append(header, '}')) && bytes.HasPrefix(field[s.offset:], []byte("null")) && schedulerSlotDepth(field[:s.offset]) == 3
	v.size = len(v.prefix) + len(v.suffix)
	keys := []string{"header"}
	w.schedulerRows = Document{Key{sourceTurnSection, "header"}: Value{JSON: s.header}}
	for i, x := range s.slots {
		r := x.seal()
		v.slots = append(v.slots, r)
		keys = r.addRows(w, i, keys)
		v.size += len(r.wire)
		if i > 0 {
			v.size++
		}
		v.valid = v.valid && r.valid
		v.repair = v.repair || r.repair
	}
	w.schedulerRows[Key{sourceTurnSection, ""}] = slotManifest(keys)
	return v
}

// Count containers at the marker in an already syntax-checked member. The
// usual slot is inside the world, source turn, and scheduler objects. Other
// depths and a marker inside quoted text require the complete syntax oracle.
func schedulerSlotDepth(prefix []byte) int {
	depth := 1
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
		case ']', '}':
			depth--
		}
	}
	if quoted {
		return -1
	}
	return depth
}

func (s *storedScheduler) appendTo(b []byte) []byte {
	b = append(b, s.prefix...)
	for i, r := range s.slots {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, r.wire...)
	}
	return append(b, s.suffix...)
}
func (s *storedScheduler) equal(t *storedScheduler) bool {
	if s.size != t.size || !bytes.Equal(s.prefix, t.prefix) || !bytes.Equal(s.suffix, t.suffix) || len(s.slots) != len(t.slots) {
		return false
	}
	for i, x := range s.slots {
		y := t.slots[i]
		if x != y && !bytes.Equal(x.wire, y.wire) {
			return false
		}
	}
	return true
}

// StorageSlot returns opaque immutable storage, never a gameplay admission.
func (w *World) StorageSlot(i int) (SlotWire, bool) {
	if w.scheduler == nil || i < 0 || i >= len(w.scheduler.slots) {
		return SlotWire{}, false
	}
	s := w.scheduler.slots[i]
	return SlotWire{stored: s, size: len(s.wire)}, true
}
