package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"slices"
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

func measureWire[T any](row *T, prior measuredWire[T]) measuredWire[T] {
	if row == nil {
		return measuredWire[T]{}
	}
	if prior.matches(row) {
		return prior
	}
	raw, err := json.Marshal(row)
	if err != nil || len(raw) > maxNativeSchedulerWorkBytes {
		return measuredWire[T]{}
	}
	detached, err := ownedSchedulerWorkCopier.CopyReflect(reflect.ValueOf(row))
	if err != nil {
		return measuredWire[T]{}
	}
	p := measuredWire[T]{detached.Interface().(*T), len(raw)}
	if !p.matches(row) {
		return measuredWire[T]{}
	}
	return p
}

type schedulerHistoryWire struct {
	remainder       measuredWire[NativeSourceSchedulerWork]
	matching        []measuredWire[NativeSourceMatchingPass]
	human           []measuredWire[NativeSourceHumanSort]
	currentMatching measuredWire[NativeSourceMatchingPass]
	currentHuman    measuredWire[NativeSourceHumanSort]
}

func measurePassHistory[T any](rows []*T, old []measuredWire[T], current measuredWire[T]) []measuredWire[T] {
	if len(rows) == 0 {
		return nil
	}
	var out []measuredWire[T]
	if len(rows) != len(old) {
		out = make([]measuredWire[T], len(rows))
		copy(out, old)
	}
	for i, row := range rows {
		prior := current
		if i < len(old) {
			prior = old[i]
		}
		next := measureWire(row, prior)
		if out != nil {
			out[i] = next
		} else if prior != next {
			out = slices.Clone(old)
			out[i] = next
		}
	}
	if out != nil {
		return out
	}
	return old
}
func (w *NativeSourceSchedulerWork) measureHistoryWire() {
	h := &w.HistoryWire
	h.matching = measurePassHistory(w.MatchingHistory, h.matching, h.currentMatching)
	h.human = measurePassHistory(w.HumanSortHistory, h.human, h.currentHuman)
	h.currentMatching = measureWire(w.Matching, h.currentMatching)
	h.currentHuman = measureWire(w.HumanSort, h.currentHuman)
	remainder, _ := w.wireRemainder(maxNativeSchedulerWorkBytes)
	h.remainder = measureWire(&remainder, h.remainder)
}

func omitMeasuredPasses[T any](rows []*T, sizes []measuredWire[T]) ([]*T, int) {
	var out []*T
	n := 0
	for i := 0; i < min(len(rows), len(sizes)); i++ {
		if sizes[i].matches(rows[i]) {
			if out == nil {
				out = slices.Clone(rows)
			}
			out[i] = nil
			n += sizes[i].size - len("null")
		}
	}
	if out == nil {
		return rows, 0
	}
	return out, n
}
func (w *NativeSourceSchedulerWork) withoutMeasuredHistory() (NativeSourceSchedulerWork, int) {
	out := *w
	out.HistoryWire = schedulerHistoryWire{}
	h := w.HistoryWire
	var m, s int
	out.MatchingHistory, m = omitMeasuredPasses(w.MatchingHistory, h.matching)
	out.HumanSortHistory, s = omitMeasuredPasses(w.HumanSortHistory, h.human)
	n := m + s
	// Work always has required fields after the optional receipt. Omitting a
	// current receipt thus removes its quoted field name, colon and one comma.
	if h.currentMatching.matches(w.Matching) {
		out.Matching = nil
		n += len(`"matching":,`) + h.currentMatching.size
	}
	if h.currentHuman.matches(w.HumanSort) {
		out.HumanSort = nil
		n += len(`"human_sort":,`) + h.currentHuman.size
	}
	return out, n
}
