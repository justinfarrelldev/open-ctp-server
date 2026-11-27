package engine

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// A historical Sort observes ordered coordinates exactly once. Share that
// observation across private scheduler branches, never a live map or mutable
// points slice. The zero value is null, distinct from a non-nil empty array.
// Unmarshal replaces the receiving handle; it never updates shared storage.
type frozenSortGeometry struct{ data *sortGeometryData }
type sortGeometryData struct {
	points    []nativeHumanSortPoint
	json      string
	validUTF8 bool
	// Literal HTML-sensitive bytes in compact json. Each grows from one byte
	// to six when the enclosing json.Marshal escapes it. The point encoder
	// already escapes U+2028 and U+2029 even with HTML escaping disabled.
	htmlBytes int
}

var lastSortGeometry atomic.Pointer[sortGeometryData]

var emptySortGeometry = frozenSortGeometry{&sortGeometryData{points: []nativeHumanSortPoint{}, json: "[]", validUTF8: true}}

// Takes ownership of newly produced points. Only the capture and strict JSON
// decoder build these arrays; neither retains them after this call.
func ownSortGeometry(owned []nativeHumanSortPoint) (frozenSortGeometry, error) {
	if owned == nil {
		return frozenSortGeometry{}, nil
	}
	if len(owned) == 0 {
		return emptySortGeometry, nil
	}
	var wire bytes.Buffer
	enc := json.NewEncoder(&wire)
	enc.SetEscapeHTML(false) // Leave HTML escaping to the containing encoder.
	if err := enc.Encode(owned); err != nil {
		return frozenSortGeometry{}, err
	}
	raw := wire.Bytes()[:wire.Len()-1]
	valid := true
	for _, p := range owned {
		if !utf8.ValidString(p.ID) {
			valid = false
			break
		}
	}
	const maxSharedBytes = 1 << 20
	if valid && len(raw) <= maxSharedBytes {
		if old := lastSortGeometry.Load(); old != nil && old.json == string(raw) {
			return frozenSortGeometry{old}, nil
		}
	}
	wireText := string(raw)
	data := &sortGeometryData{points: owned, json: wireText, validUTF8: valid,
		htmlBytes: strings.Count(wireText, "<") + strings.Count(wireText, ">") + strings.Count(wireText, "&"),
	}
	if valid && len(raw) <= maxSharedBytes {
		// A small tile ID may be a substring of a much larger caller buffer.
		// Keep the shared entry bounded by its own observation, not that buffer.
		for i := range owned {
			owned[i].ID = strings.Clone(owned[i].ID)
		}
		lastSortGeometry.Store(data)
	}
	return frozenSortGeometry{data}, nil
}
func (g frozenSortGeometry) wire() string {
	if g.data == nil {
		return "null"
	}
	return g.data.json
}
func (g frozenSortGeometry) MarshalJSON() ([]byte, error) { return []byte(g.wire()), nil }
func (g *frozenSortGeometry) UnmarshalJSON(raw []byte) error {
	if old := lastSortGeometry.Load(); old != nil && old.json == string(raw) {
		g.data = old
		return nil
	}
	var points []nativeHumanSortPoint
	if err := json.Unmarshal(raw, &points); err != nil {
		return err
	}
	next, err := ownSortGeometry(points)
	if err == nil {
		*g = next
	}
	return err
}
func (g frozenSortGeometry) len() int {
	if g.data == nil {
		return 0
	}
	return len(g.data.points)
}
func (g frozenSortGeometry) all(yield func(nativeHumanSortPoint) bool) {
	if g.data != nil {
		for _, p := range g.data.points {
			if !yield(p) {
				return
			}
		}
	}
}
func (g frozenSortGeometry) equal(other frozenSortGeometry) bool {
	if g.data == other.data {
		return true
	}
	if g.data == nil || other.data == nil {
		return false
	}
	if g.data.validUTF8 && other.data.validUTF8 {
		return g.data.json == other.data.json
	}
	return slices.Equal(g.data.points, other.data.points)
}

// Budget for the remainder encoded with [] in place of these coordinates.
func (g *sortGeometryData) remainingWireLimit(limit int) int {
	n, html := len("null")-len("[]"), 0
	if g != nil {
		n, html = len(g.json)-len("[]"), g.htmlBytes
	}
	if n > limit || html > (limit-n)/5 {
		return -1
	}
	return limit - n - 5*html
}
