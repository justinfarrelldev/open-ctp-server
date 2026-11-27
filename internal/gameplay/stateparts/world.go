package stateparts

import (
	"bytes"
	"encoding/json"
)

// Section is one field emitted by the canonical State encoder, in wire order.
// For a plain section, Field contains the quoted key, colon and encoded value
// (no outer braces). Specialized sections carry their encoding privately.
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
	scheduler     *storedScheduler
	fields        []worldField // ordered immutable sections; cold reads instead own body
	fieldIndex    map[string]int
	size          int
	frozen        map[string]*frozenField
	body          []byte
	sections      map[string]rawSection
	schedulerRows Document
	tiles         *tileRows // eligible canonical writer windows
	postgresTiles *tileRows // read-only comparison windows, never emitted by EncodeTileSectionFrom
}

// EncodeWorld joins admitted fields without decoding or re-encoding their values.
// Canonical State section names are plain ASCII identifiers (no JSON escaping).
func EncodeWorld(fields []Section) *World {
	return EncodeWorldFrom(fields, nil)
}

// Each field owns an independent allocation. Keeping a large unchanged section
// across transactions must not retain old unrelated sections or whole worlds.
type worldField struct {
	scheduler     *storedScheduler
	raw           []byte
	valid, repair bool
}

// EncodeWorldFrom carries a predecessor section only for the same frozen writer
// or the same complete indexed tile array. Arbitrary input fields are copied.
func EncodeWorldFrom(fields []Section, base *World) *World {
	w := &World{fields: make([]worldField, 0, len(fields)), fieldIndex: make(map[string]int, len(fields)), sections: make(map[string]rawSection, len(fields)), size: 2}
	for i, f := range fields {
		if f.scheduler != nil {
			s := f.scheduler.store()
			w.scheduler = s
			w.fields = append(w.fields, worldField{scheduler: s, valid: s.valid, repair: s.repair})
			w.sections[f.Name] = nil
			w.size += s.size
			if i > 0 {
				w.size++
			}
			continue
		}
		var field worldField
		if base != nil {
			field = base.priorField(f)
		}
		if field.raw == nil {
			field = w.encodeField(f)
		}
		if f.frozen != nil {
			if w.frozen == nil {
				w.frozen = make(map[string]*frozenField)
			}
			w.frozen[f.Name] = f.frozen
		}
		if f.tiles != nil {
			w.tiles = f.tiles.index
		}
		w.sections[f.Name] = field.raw[len(f.Name)+3:]
		w.fieldIndex[f.Name] = i
		w.fields = append(w.fields, field)
		w.size += len(field.raw)
		if i != 0 {
			w.size++
		}
	}
	return w
}

func (w *World) priorField(f Section) worldField {
	idx, ok := w.fieldIndex[f.Name]
	if !ok {
		return worldField{}
	}
	if f.frozen != nil && f.frozen == w.frozen[f.Name] || f.tiles != nil && f.tiles.index != nil && f.tiles.index == w.tiles {
		return w.fields[idx]
	}
	return worldField{}
}

// Only the scheduler row and tile indexes are published. The append buffer
// is local to this field; it never becomes the enclosing World's cold body.
func (w *World) encodeField(f Section) worldField {
	n := len(f.Field) + 2
	if f.tiles != nil {
		n += f.tiles.size
	}
	if f.frozen != nil {
		n += len(f.frozen.wire)
	}
	// Validate at the actual nesting depth, including the outer object.
	b := World{body: make([]byte, 1, n)}
	b.body[0] = '{'
	switch {
	case f.tiles != nil:
		f.tiles.appendField(&b)
	case f.frozen != nil:
		b.body = append(b.body, f.frozen.wire...)
	default:
		b.body = append(b.body, f.Field...)
	}
	doc := append(b.body, '}')
	raw := doc[1 : len(doc)-1 : len(doc)-1]
	return worldField{raw: raw, valid: json.Valid(doc), repair: bytes.Contains(raw, []byte(`\ufffd`))}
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
func (w *World) Bytes() []byte {
	if w.fields == nil {
		return bytes.Clone(w.body)
	}
	b := make([]byte, 1, w.size)
	b[0] = '{'
	for i, f := range w.fields {
		if i > 0 {
			b = append(b, ',')
		}
		if f.scheduler != nil {
			b = f.scheduler.appendTo(b)
		} else {
			b = append(b, f.raw...)
		}
	}
	return append(b, '}')
}

// HasUTF8RepairEscape reports a possible lossy Go string encoding. The JSON
// encoder emits this escape (rather than literal U+FFFD) for invalid UTF-8.
// False positives from embedded JSON/text merely force cold typed admission.
func (w *World) HasUTF8RepairEscape() bool {
	for _, f := range w.fields {
		if f.repair {
			return true
		}
	}
	return bytes.Contains(w.body, []byte(`\ufffd`))
}

// Each member was checked with its outer object at construction. If that
// check failed, use the full document as the final syntax oracle.
func (w *World) ValidJSON() bool {
	if w.fields == nil {
		return json.Valid(w.body)
	}
	for _, f := range w.fields {
		if !f.valid {
			return json.Valid(w.Bytes())
		}
	}
	return true
}
func (w *World) Size() int {
	if w.fields != nil {
		return w.size
	}
	return len(w.body)
}
func (w *World) PatchJSON(next *World) ([]byte, error) {
	var oldSlots, newSlots Document
	if w.scheduler != nil && next.scheduler != nil {
		oldSlots, newSlots = w.scheduler.changedRows(next.scheduler)
	} else {
		oldSlots, newSlots = w.schedulerDocument(), next.schedulerDocument()
	}
	p, err := diffSectionsExcept(w.sections, next.sections, oldSlots, newSlots, w.comparisonTiles(), next.comparisonTiles(), func(name string) bool { return w.sameFrozenSection(next, name) })
	if err != nil {
		return nil, err
	}
	return json.Marshal(p)
}

func (w *World) comparisonTiles() *tileRows {
	if w.tiles != nil {
		return w.tiles
	}
	return w.postgresTiles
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
