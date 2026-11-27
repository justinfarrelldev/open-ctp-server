package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"sync"
)

// A pass receipt remains publicly mutable. Compare it to an independently
// owned object before using its measured size. Neither a matching digest
// nor an unchanged checkpoint proves equality of the surrounding receipt.
type measuredWire[T any] struct {
	owned *T
	size  int
}

func (p measuredWire[T]) matches(row *T) bool {
	return p.owned != nil && row != nil && equalPassWireValue(reflect.ValueOf(p.owned).Elem(), reflect.ValueOf(row).Elem())
}

// Unlike DeepEqual, the codec distinguishes +0 and -0. The left operand
// is a private acyclic snapshot; unknown future field kinds miss closed.
func equalPassWireValue(a, b reflect.Value) bool {
	switch a.Kind() {
	case reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return equalPassWireValue(a.Elem(), b.Elem())
	case reflect.Struct:
		// The two sealed leaf types own immutable storage. In particular, never
		// walk the map's points just to compare two historical observations.
		switch a.Type() {
		case reflect.TypeFor[frozenSortGeometry]():
			return a.Interface().(frozenSortGeometry).wire() == b.Interface().(frozenSortGeometry).wire()
		case reflect.TypeFor[passCheckpoint](), reflect.TypeFor[NativeSourceCallbackReference]():
			return a.Equal(b)
		}
		for i := 0; i < a.NumField(); i++ {
			if !equalPassWireValue(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		if a.Type().Elem().Kind() == reflect.Uint8 {
			return bytes.Equal(a.Bytes(), b.Bytes())
		}
		fallthrough
	case reflect.Array:
		for i := 0; i < a.Len(); i++ {
			if !equalPassWireValue(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		if a.Type().Key().Kind() != reflect.String || a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		it := a.MapRange()
		for it.Next() {
			v := b.MapIndex(it.Key())
			if !v.IsValid() || !equalPassWireValue(it.Value(), v) {
				return false
			}
		}
		return true
	case reflect.Float32, reflect.Float64:
		return math.Float64bits(a.Float()) == math.Float64bits(b.Float())
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return a.Equal(b)
	default:
		return false
	}
}

// Size entries own a decode of compact JSON, never a child of the caller's
// work. Only stripped values reach this cache (no bulk checkpoints or map
// geometry). Keys select candidates; complete value equality authorizes hits.
type wireSizeMemo[T any] struct {
	mu      sync.RWMutex
	entries map[string]measuredWire[T]
	bytes   int
}

const (
	maxWireMemoEntries = 128
	maxWireMemoBytes   = 4 << 20 // compact wire bytes represented by all entries in one memo
)

func (m *wireSizeMemo[T]) candidate(key string) measuredWire[T] {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.entries[key]
}

func (m *wireSizeMemo[T]) size(key string, row *T) (int, error) {
	if prior := m.candidate(key); prior.matches(row) {
		return prior.size, nil
	}
	return m.measure(key, row)
}

func (m *wireSizeMemo[T]) measure(key string, row *T) (int, error) {
	raw, err := json.Marshal(row)
	if err != nil {
		return 0, err
	}
	if len(key) > 128 || len(raw) > maxWireMemoBytes {
		return len(raw), nil
	}
	var owned T
	next := measuredWire[T]{&owned, len(raw)}
	if json.Unmarshal(raw, &owned) != nil || !next.matches(row) {
		return len(raw), nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bytes -= m.entries[key].size
	if m.entries == nil || len(m.entries) >= maxWireMemoEntries || m.bytes+len(raw) > maxWireMemoBytes {
		m.entries = make(map[string]measuredWire[T])
		m.bytes = 0
	}
	m.entries[strings.Clone(key)] = next
	m.bytes += len(raw)
	return len(raw), nil
}

// The replacement owns its entire graph, although it can share unmodified
// records with the prior immutable measurement. Keep a later writer's entry
// on races; callers can still use the exact size they computed locally.
func (m *wireSizeMemo[T]) replaceMeasurement(key string, prior, next measuredWire[T]) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries[key].owned != prior.owned || m.bytes-prior.size+next.size > maxWireMemoBytes {
		return
	}
	m.bytes += next.size - prior.size
	m.entries[key] = next
}

type plainSchedulerWire NativeSourceSchedulerWork

var matchingWireSizes wireSizeMemo[NativeSourceMatchingPass]
var humanWireSizes wireSizeMemo[NativeSourceHumanSort]
var remainderWireSizes wireSizeMemo[plainSchedulerWire]

// Replace successfully measured receipts only. On an encoding failure leave
// the offending value in place so the enclosing encoder orders its errors.
// The caller owns the projected envelope and both history slices.
func omitSizedReceipts(w *NativeSourceSchedulerWork, limit int) int {
	take := func(size, overhead int, err error) bool {
		if err != nil {
			return false
		}
		delta := size + overhead
		if delta > limit {
			limit = -1
		} else {
			limit -= delta
		}
		return true
	}
	for i, p := range w.MatchingHistory {
		if p != nil {
			if n := p.wireSize(); n >= 0 && take(n, -len("null"), nil) {
				w.MatchingHistory[i] = nil
			}
		}
	}
	for i, p := range w.HumanSortHistory {
		if p != nil {
			if p.wire != nil && take(p.wire.escapedSize, -len("null"), nil) {
				w.HumanSortHistory[i] = nil
			}
		}
	}
	if p := w.Matching; p != nil {
		n, err := matchingReceiptSize(p)
		if take(n, len(`"matching":,`), err) {
			w.Matching = nil
		}
	}
	if p := w.HumanSort; p != nil {
		n, err := humanWireSizes.size(p.Digest, p)
		if take(n, len(`"human_sort":,`), err) {
			w.HumanSort = nil
		}
	}
	return limit
}
