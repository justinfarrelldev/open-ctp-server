package stateparts

import "encoding/json"

// SlotWire holds already-encoded immutable field fragments until the final
// world join. A pass is marshaled once, not parsed out of the joined slot.
type SlotWire struct {
	sortShell       sortShellSpan
	wire, shell     [][]byte
	size, shellSize int
	rows            [len(passFamilies)][]wireSpan // offsets in wire, not in caller-owned State
	current         [len(passFamilies)]bool
}

func PlainSlot(raw []byte) SlotWire { return SlotWire{wire: [][]byte{raw}, size: len(raw)} }

type sortIdentity struct{ _ byte }

// SlotSort owns the complete canonical field, including its small header.
// Its encoder never exposes the allocation to a caller that could edit it.
type SlotSort struct {
	id    *sortIdentity
	field []byte
}

func EncodeSlotSort[T any](s T) (*SlotSort, error) {
	raw, err := json.Marshal(struct {
		Sort T `json:"sort"`
	}{s})
	if err != nil {
		return nil, err
	}
	return &SlotSort{new(sortIdentity), raw[1 : len(raw)-1]}, nil
}
func (s *SlotSort) Size() int { return len(s.field) }

// Each ordinary Field includes its key and colon, without a comma. For the
// four detached fields Name is the canonical key and Records are encoded
// values in order (including literal null history entries).
type SlotWorkField struct {
	Sort    *SlotSort
	Field   []byte
	Name    string
	Records []RecordWire
}

// RecordWire is a single encoded JSON value in contiguous wire order.
type RecordWire [][]byte

type wireSpan struct{ first, end int }

func (s *SlotWire) write(raw []byte, wire, shell bool) {
	if wire {
		s.size += len(raw)
		s.wire = append(s.wire, raw)
	}
	if shell {
		s.shellSize += len(raw)
		s.shell = append(s.shell, raw)
	}
}

// ArchivedSlot preserves the original order of both containing structs;
// its second projection omits only the four pass fields. No byte scanning or
// sentinel substitution is involved. All inputs come from encoding/json.
func ArchivedSlot(before [][]byte, work []SlotWorkField, after [][]byte) SlotWire {
	var s SlotWire
	var currentIndex [len(passFamilies)]wireSpan
	both := func(b []byte) { s.write(b, true, true) }
	comma := []byte(",")
	both([]byte("{"))
	for _, f := range before {
		both(f)
		both(comma)
	}
	both([]byte(`"work":{`))
	hasShellField := false
	for i, f := range work {
		if i > 0 {
			s.write(comma, true, false)
		}
		if f.Name == "" {
			if hasShellField {
				s.write(comma, false, true)
			}
			hasShellField = true
			if f.Sort != nil {
				s.sortShell = sortShellSpan{id: f.Sort.id, start: 1 + s.shellSize, end: 1 + s.shellSize + len(f.Sort.field)} // envelope starts with [
				both(f.Sort.field)
			} else {
				both(f.Field)
			}
			continue
		}
		family, history := archiveField(f.Name)
		s.write([]byte(`"`+f.Name+`":`), true, false)
		if history {
			s.write([]byte("["), true, false)
		} else {
			s.current[family] = true
		}
		for j, row := range f.Records {
			if j > 0 {
				s.write(comma, true, false)
			}
			span := wireSpan{len(s.wire), len(s.wire) + len(row)}
			if history {
				s.rows[family] = append(s.rows[family], span)
			} else {
				currentIndex[family] = span
			}
			for _, part := range row {
				s.write(part, true, false)
			}
		}
		if history {
			s.write([]byte("]"), true, false)
		}
	}
	both([]byte("}"))
	for _, f := range after {
		both(comma)
		both(f)
	}
	both([]byte("}"))
	for f, present := range s.current {
		if present {
			s.rows[f] = append(s.rows[f], currentIndex[f])
		}
	}
	return s
}
func archiveField(name string) (family int, history bool) {
	for i, f := range passFamilies {
		switch name {
		case f.history:
			return i, true
		case f.current:
			return i, false
		}
	}
	panic("unknown typed archive field: " + name)
}

func (s SlotWire) appendRows(w *World, rows Document, i int, keys []string) []string {
	start := len(w.body)
	if s.shell == nil {
		for _, p := range s.wire {
			w.body = append(w.body, p...)
		}
		key := slotMember(i)
		rows[Key{sourceTurnSection, key}] = Value{JSON: w.body[start:]}
		return append(keys, key)
	}
	// Record windows into the World's buffer: after EncodeWorld even a caller
	// that overwrites the original fragments cannot change any stored row.
	offsets := make([]int, len(s.wire)+1)
	for j, p := range s.wire {
		offsets[j] = len(w.body)
		w.body = append(w.body, p...)
	}
	offsets[len(s.wire)] = len(w.body)
	a := passArchives{current: s.current}
	for f, indexes := range s.rows {
		a.rows[f] = make([]json.RawMessage, len(indexes))
		for j, k := range indexes {
			a.rows[f][j] = w.body[offsets[k.first]:offsets[k.end]]
		}
	}
	envelope := make([]byte, 1, s.shellSize+32)
	envelope[0] = '['
	for _, p := range s.shell {
		envelope = append(envelope, p...)
	}
	if s.sortShell.id != nil {
		if w.sortShells == nil {
			w.sortShells = make(map[Key]sortShellSpan)
		}
		w.sortShells[Key{sourceTurnSection, archiveSlotKey(i)}] = s.sortShell
	}
	return a.appendEnvelopeRows(envelope, rows, i, keys)
}
