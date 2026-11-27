package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync/atomic"
)

// ArchivedHumanSort owns canonical retired evidence, not a live callback grant.
// Writers replace a record; a decoded or newly archived record starts a new lineage.
// No parsed maps, slices or validation receipts are reachable from a State.
type ArchivedHumanSort struct{ wire *archivedHumanSortWire }
type archivedHumanSortWire struct {
	json        string
	escapedSize int
	generation  uint64
	source      string // original decodable bytes when a normalized image cannot round-trip
	applyWriter bool
	writer      *archivedHumanSortWire // nil when the legacy writer preserves these bytes
}

func cloneArchivedSorts(input []*ArchivedHumanSort) []*ArchivedHumanSort {
	if input == nil {
		return nil
	}
	out := make([]*ArchivedHumanSort, len(input))
	for i, h := range input {
		out[i] = copyMapValue(h)
	}
	return out
}

// ArchiveNativeSourceHumanSort detaches and checks the retired row’s wire shape.
// Semantic admission still requires its predecessor, successor and live world.
func ArchiveNativeSourceHumanSort(h *NativeSourceHumanSort) (*ArchivedHumanSort, error) {
	if h == nil {
		return nil, nil
	}
	raw, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	var a ArchivedHumanSort
	if err = a.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	return &a, nil
}
func (a *ArchivedHumanSort) UnmarshalJSON(raw []byte) error {
	var h NativeSourceHumanSort
	if err := json.Unmarshal(raw, &h); err != nil {
		return err
	}
	// Leave HTML escaping to the enclosing encoder; work’s byte limit uses
	// json.Marshal, which always escapes these three literal bytes.
	wire, err := encodeArchivedSort(&h)
	if err != nil {
		return err
	}
	// The historical writer can materialize nil Explore overlays. Compare once
	// at ingress; a codec copy keeps the raw image, while the actual writer
	// transfers to its idempotent projection without walking the archive.
	projected, err := encodeArchivedSort(cloneNativeSourceHumanSort(&h))
	if err != nil {
		return err
	}
	if !wire.codecReadable() {
		wire.source = string(raw)
	}
	if projected.json != wire.json {
		if !projected.codecReadable() {
			projected.source = wire.json
			if wire.source != "" {
				projected.source = wire.source
			}
			projected.applyWriter = true
		}
		wire.writer = projected
	}
	a.wire = wire
	return nil
}

// The containing field codec uses HTML escaping and enforces nested byte/shape
// bounds. A writer image may not satisfy a subsequent codec (e.g. [] -> null).
func (w *archivedHumanSortWire) codecReadable() bool {
	raw, err := json.Marshal(json.RawMessage(w.json))
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, new(NativeSourceHumanSort)) == nil
}
func encodeArchivedSort(h *NativeSourceHumanSort) (*archivedHumanSortWire, error) {
	var canonical bytes.Buffer
	enc := json.NewEncoder(&canonical)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(h); err != nil {
		return nil, err
	}
	wire := strings.TrimSuffix(canonical.String(), "\n")
	size := len(wire) + 5*(strings.Count(wire, "<")+strings.Count(wire, ">")+strings.Count(wire, "&"))
	return &archivedHumanSortWire{json: wire, escapedSize: size, generation: h.Callback.FrameGeneration}, nil
}
func (a ArchivedHumanSort) MarshalJSON() ([]byte, error) {
	if a.wire == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return []byte(a.wire.json), nil
}

// Read returns detached typed data, including every nested observation.
func (a *ArchivedHumanSort) Read() (*NativeSourceHumanSort, error) {
	if a == nil {
		return nil, nil
	}
	if a.wire == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	var h NativeSourceHumanSort
	raw := a.wire.json
	if a.wire.source != "" {
		raw = a.wire.source
	}
	if err := json.Unmarshal([]byte(raw), &h); err != nil {
		return nil, err
	}
	// The general Sort decoder may intern the point array. Rebuild this
	// private image from the sealed bytes, not from a shared mutable slice.
	if p := h.Provenance; p != nil && p.Geometry.data != nil {
		g := *p.Geometry.data
		g.points = nil
		if err := json.Unmarshal([]byte(g.json), &g.points); err != nil {
			return nil, err
		}
		p.Geometry.data = &g
	}
	if a.wire.applyWriter {
		return cloneNativeSourceHumanSort(&h), nil
	}
	return &h, nil
}

type archivedSortRead struct {
	wire *archivedHumanSortWire
	sort *NativeSourceHumanSort
}

var recentArchivedSortRead atomic.Pointer[archivedSortRead]

// Only synchronous, read-only history validators borrow this decoded image.
func (a *ArchivedHumanSort) readForValidation() (*NativeSourceHumanSort, error) {
	if a != nil && a.wire != nil {
		if r := recentArchivedSortRead.Load(); r != nil && r.wire == a.wire {
			return r.sort, nil
		}
	}
	h, err := a.Read()
	if h != nil && err == nil && a.wire.cacheable() {
		recentArchivedSortRead.Store(&archivedSortRead{a.wire, h})
	}
	return h, err
}

func (w *archivedHumanSortWire) cacheable() bool {
	return w != nil && w.source == "" && w.escapedSize <= maxNativeSchedulerWorkBytes
}
