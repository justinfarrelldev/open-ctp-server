package stateparts

import (
	"bytes"
	"encoding/json"
)

// SlotPass owns one immutable retired row. Copies identify the same storage;
// even independently frozen byte-identical records have different identities.
type SlotPass struct{ data *storedPass }
type storedPass struct {
	raw, probe    []byte
	valid, repair bool
}
type passInsert struct {
	at   int
	pass SlotPass
}

// EncodeSlotPass seals the canonical encoding without lending caller buffers.
func EncodeSlotPass(row any) (SlotPass, error) {
	raw, err := json.Marshal(row)
	if err != nil {
		return SlotPass{}, err
	}
	return sealSlotPass(raw), nil
}

func sealSlotPass(raw []byte) SlotPass {
	p := &storedPass{raw: raw, valid: json.Valid(raw), repair: bytes.Contains(raw, []byte(`\ufffd`))}
	// Validate a new slot's frame without rescanning this row. A complete JSON
	// value of equal maximum nesting depth exercises the same decoder limit.
	// Newlines on both sides require a value boundary (not a quoted string).
	depth := 0
	if p.valid {
		_, depth = containerDepth(raw, 0)
	}
	p.probe = make([]byte, 0, 3+2*depth)
	p.probe = append(p.probe, '\n')
	for range depth {
		p.probe = append(p.probe, '[')
	}
	p.probe = append(p.probe, '0')
	for range depth {
		p.probe = append(p.probe, ']')
	}
	p.probe = append(p.probe, '\n')
	return SlotPass{p}
}

// HistoryPass returns an opaque retained row, never a current-pass or gameplay receipt.
func (s SlotWire) HistoryPass(name string, i int) SlotPass {
	family, history := archiveField(name)
	if !history {
		return SlotPass{}
	}
	rows := s.history[family]
	if s.stored != nil {
		rows = s.stored.history[family]
	}
	if i < 0 || i >= len(rows) {
		return SlotPass{}
	}
	return rows[i]
}
