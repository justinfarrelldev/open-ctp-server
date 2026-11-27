package stateparts

import (
	"bytes"
	"encoding/json"
)

// Section is one field emitted by the canonical State encoder, in wire order.
// Field contains the quoted key, colon and encoded value (no outer braces).
type Section struct {
	Name      string
	Field     []byte
	frozen    *frozenField
	scheduler *slotEncoding
	tiles     *encodedTiles
}

// FreezeSection detaches a complete plain canonical field. Its identity can be
// carried by an authoritative writer; independently encoded fields never match.
func FreezeSection(name string, field []byte) Section {
	return Section{Name: name, frozen: &frozenField{string(field)}}
}

type frozenField struct{ wire string }

// World owns the exact canonical document. Section windows are private and
// immutable, including while the same committed world is used by two readers.
type World struct {
	sortShells    map[Key]sortShellSpan
	frozen        map[string]*frozenField
	body          []byte
	sections      map[string]rawSection
	schedulerRows Document
	tiles         *tileRows
}

// EncodeWorld joins admitted fields without decoding or re-encoding their values.
// Canonical State section names are plain ASCII identifiers (no JSON escaping).
func EncodeWorld(fields []Section) *World {
	n := 2
	for _, f := range fields {
		n += len(f.Field) + 1
		if f.frozen != nil {
			n += len(f.frozen.wire)
		}
		if f.tiles != nil {
			n += f.tiles.size
		}
		if f.scheduler != nil {
			for _, slot := range f.scheduler.slots {
				n += slot.size + 1
			}
		}
	}
	w := &World{body: make([]byte, 0, n), sections: make(map[string]rawSection, len(fields))}
	w.body = append(w.body, '{')
	for i, f := range fields {
		if i > 0 {
			w.body = append(w.body, ',')
		}
		start := len(w.body) + len(f.Name) + 3
		if f.tiles != nil {
			f.tiles.appendField(w)
		} else if f.frozen != nil {
			w.body = append(w.body, f.frozen.wire...)
			if w.frozen == nil {
				w.frozen = make(map[string]*frozenField)
			}
			w.frozen[f.Name] = f.frozen
		} else if f.scheduler == nil {
			w.body = append(w.body, f.Field...)
		} else {
			f.scheduler.appendField(w, f.Field)
		}
		w.sections[f.Name] = w.body[start:]
	}
	w.body = append(w.body, '}')
	return w
}

// ReadWorld indexes untrusted or PostgreSQL-reordered bytes using the ordinary
// JSON decoder. Keep its storage independent of the caller's buffer.
func ReadWorld(raw []byte) (*World, error) {
	body := bytes.Clone(raw)
	m, e := readSections(body)
	if e != nil {
		return nil, e
	}
	return &World{body: body, sections: m}, nil
}
func (w *World) Bytes() []byte { return bytes.Clone(w.body) }

// HasUTF8RepairEscape reports a possible lossy Go string encoding. The JSON
// encoder emits this escape (rather than literal U+FFFD) for invalid UTF-8.
// False positives from embedded JSON/text merely force cold typed admission.
func (w *World) HasUTF8RepairEscape() bool { return bytes.Contains(w.body, []byte(`\ufffd`)) }

// ValidJSON checks the complete stored document without making a second
// copy. A valid field may exceed the nesting limit once its parent is added.
func (w *World) ValidJSON() bool { return json.Valid(w.body) }
func (w *World) Size() int       { return len(w.body) }
func (w *World) PatchJSON(next *World) ([]byte, error) {
	var sameEnvelope func(Key) bool
	if len(w.sortShells) != 0 && len(next.sortShells) != 0 {
		sameEnvelope = func(k Key) bool { return w.sameSortShell(next, k) }
	}
	p, err := diffSectionsExcept(w.sections, next.sections, w.schedulerRows, next.schedulerRows, w.tiles, next.tiles, func(name string) bool { return w.sameFrozenSection(next, name) }, sameEnvelope)
	if err != nil {
		return nil, err
	}
	return json.Marshal(p)
}

func (w *World) sameFrozenSection(next *World, name string) bool {
	f := w.frozen[name]
	return f != nil && f == next.frozen[name]
}

// A writer-proven field covers only one window in the indexed envelope.
// Counts, flags, goals and every other field must still compare exactly.
type sortShellSpan struct {
	id         *sortIdentity
	start, end int
}

func (w *World) sameSortShell(next *World, k Key) bool {
	a, b := w.sortShells[k], next.sortShells[k]
	if a.id == nil || a.id != b.id || a.start != b.start {
		return false
	}
	left, right := w.schedulerRows[k].JSON, next.schedulerRows[k].JSON
	return bytes.Equal(left[:a.start], right[:b.start]) && bytes.Equal(left[a.end:], right[b.end:])
}
