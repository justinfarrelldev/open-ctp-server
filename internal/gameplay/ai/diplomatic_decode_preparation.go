package ai

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/jsoncopy"
)

const diplomaticDecodedLimit = 8 << 20

// This memo contains ONLY strict canonical representation decoding. No actor,
// work-CAS, world/source binding, replay or factory decision is retained. Callers
// MUST run all of those checks against their current input after every read.
var diplomaticDecodedRecords = newDiplomaticDecodedMemo(4, diplomaticDecodedLimit)

type diplomaticDecodedEntry struct {
	key    string
	record persistentDiplomaticCheckpoint
	weight uint64
}
type diplomaticDecodedMemo struct {
	mu          sync.Mutex
	entries     map[string]*diplomaticDecodedEntry
	fifo        []*diplomaticDecodedEntry
	used, limit uint64
	capacity    int
}

func newDiplomaticDecodedMemo(capacity int, limit uint64) *diplomaticDecodedMemo {
	if capacity < 0 {
		capacity = 0
	}
	if capacity > 4 {
		capacity = 4
	}
	if limit > diplomaticDecodedLimit {
		limit = diplomaticDecodedLimit
	}
	return &diplomaticDecodedMemo{entries: map[string]*diplomaticDecodedEntry{}, capacity: capacity, limit: limit}
}
func (m *diplomaticDecodedMemo) load(data []byte) (*diplomaticDecodedEntry, bool) {
	m.mu.Lock()
	entry, ok := m.entries[string(data)]
	m.mu.Unlock()
	return entry, ok
}
func (m *diplomaticDecodedMemo) store(data []byte, record persistentDiplomaticCheckpoint) {
	if m.capacity == 0 || m.limit == 0 {
		return
	}
	// Include the exact key and conservative owned typed heap BEFORE copying or
	// retaining. Unsupported future codecs/shapes use the ordinary parser only.
	weight, ok := diplomaticRecordWeight(record, uint64(len(data)), m.limit)
	if !ok {
		return
	}
	copied, err := jsoncopy.Copy(record)
	if err != nil {
		return
	}
	// Recheck actual codec-owned output shape; never trust a pre-copy estimate.
	weight, ok = diplomaticRecordWeight(copied, uint64(len(data)), m.limit)
	if !ok {
		return
	}
	entry := &diplomaticDecodedEntry{key: string(data), record: copied, weight: weight}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, present := m.entries[entry.key]; present {
		return
	}
	for len(m.fifo) >= m.capacity || m.used > m.limit-weight {
		old := m.fifo[0]
		delete(m.entries, old.key)
		m.used -= old.weight
		copy(m.fifo, m.fifo[1:])
		m.fifo[len(m.fifo)-1] = nil
		m.fifo = m.fifo[:len(m.fifo)-1]
	}
	m.entries[entry.key] = entry
	m.fifo = append(m.fifo, entry)
	m.used += weight
}

// Target is ALWAYS a new local zero record of this one fixed internal type.
// The generic decoder/custom-target API is deliberately NOT memoized.
func preparedPersistentDiplomaticRecord(ctx context.Context, raw []byte, maxBytes int) (persistentDiplomaticCheckpoint, error) {
	return diplomaticDecodedRecords.decode(ctx, raw, maxBytes)
}
func (m *diplomaticDecodedMemo) decode(ctx context.Context, raw []byte, maxBytes int) (record persistentDiplomaticCheckpoint, err error) {
	data, err := controllerEnvelopeData(ctx, raw, maxBytes)
	if err != nil {
		return record, err
	}
	if entry, found := m.load(data); found {
		copied, e := jsoncopy.Copy(entry.record)
		if e == nil {
			return copied, ctx.Err()
		}
	}
	if err := decodeStrictControllerJSON(data, &record); err != nil {
		return record, err
	}
	canonical, err := json.Marshal(&record)
	if err != nil || !bytes.Equal(canonical, data) {
		return record, fmt.Errorf("noncanonical controller component")
	}
	if err := ctx.Err(); err != nil {
		return record, err
	}
	m.store(data, record)
	return record, nil
}

var diplomaticRawType = reflect.TypeOf(json.RawMessage{})

// Released internal pair-evidence codec is a closed three-boolean raw guard,
// without callbacks/global state. The shared owned copier STILL invokes it.
var diplomaticEvidenceType = reflect.TypeOf(engine.DiplomaticEventEvidence{})
var diplomaticCodecTypes = []reflect.Type{reflect.TypeOf((*json.Marshaler)(nil)).Elem(), reflect.TypeOf((*json.Unmarshaler)(nil)).Elem(), reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem(), reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()}

type diplomaticWeightType struct {
	allowed, scalar bool
	fields          []int
}

var diplomaticWeightTypes sync.Map // fixed model types/indices only; never gameplay values
func diplomaticWeightPlan(typ reflect.Type) diplomaticWeightType {
	if found, ok := diplomaticWeightTypes.Load(typ); ok {
		return found.(diplomaticWeightType)
	}
	plan := diplomaticWeightType{allowed: true}
	plain := typ
	if typ.Kind() == reflect.Pointer {
		plain = typ.Elem()
	}
	if typ != diplomaticRawType && plain != diplomaticEvidenceType {
		for _, codec := range diplomaticCodecTypes {
			if typ.Implements(codec) || reflect.PointerTo(typ).Implements(codec) {
				plan.allowed = false
			}
		}
	}
	switch typ.Kind() {
	case reflect.Struct:
		for n := 0; n < typ.NumField(); n++ {
			field := typ.Field(n)
			if field.PkgPath != "" {
				plan.allowed = false
				break
			}
			if diplomaticScalarKind(field.Type.Kind()) && field.Type.NumMethod() == 0 && reflect.PointerTo(field.Type).NumMethod() == 0 {
				continue
			}
			plan.fields = append(plan.fields, n)
		}
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		plan.scalar = plan.allowed
	case reflect.String, reflect.Pointer, reflect.Slice, reflect.Array:
	default:
		plan.allowed = false
	}
	actual, _ := diplomaticWeightTypes.LoadOrStore(typ, plan)
	return actual.(diplomaticWeightType)
}

func diplomaticScalarKind(kind reflect.Kind) bool {
	switch kind {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

// Account complete inline storage plus every owned string/pointer/slice backing.
// 2*payload+64 per allocation conservatively includes ordinary allocator rounding
// and metadata, rather than calling serialized JSON length a typed-heap bound.
// Aliases are deliberately double-counted. Maps/interfaces/private fields and
// unknown custom codecs are uncacheable; future schemas default to fallback.
// This is retention accounting, never gameplay validation or knownness.
func diplomaticRecordWeight(record persistentDiplomaticCheckpoint, keyBytes, limit uint64) (uint64, bool) {
	var used uint64
	add := func(n uint64) bool {
		if used > limit || n > limit-used {
			return false
		}
		used += n
		return true
	}
	storage := func(n uint64) bool {
		if n > limit/2 {
			return false
		}
		return add(2*n + 64)
	}
	if !storage(keyBytes) || !storage(uint64(reflect.TypeOf(record).Size())) {
		return 0, false
	}
	var walk func(reflect.Value, int) bool
	walk = func(value reflect.Value, depth int) bool {
		if depth > 64 {
			return false
		}
		typ := value.Type()
		if value.Kind() == reflect.Pointer && value.IsNil() {
			return true
		}
		plan := diplomaticWeightPlan(typ)
		if !plan.allowed {
			return false
		}
		if plan.scalar {
			return true
		}
		switch value.Kind() {
		case reflect.Struct:
			for _, n := range plan.fields {
				if !walk(value.Field(n), depth+1) {
					return false
				}
			}
			return true
		case reflect.String:
			if value.Len() == 0 {
				return true
			}
			return storage(uint64(value.Len()))
		case reflect.Pointer:
			if value.IsNil() {
				return true
			}
			return storage(uint64(typ.Elem().Size())) && walk(value.Elem(), depth+1)
		case reflect.Slice:
			if value.IsNil() {
				return true
			}
			size := uint64(typ.Elem().Size())
			count := uint64(value.Cap())
			if size != 0 && count > limit/size {
				return false
			}
			if !storage(size * count) {
				return false
			}
			if diplomaticWeightPlan(typ.Elem()).scalar {
				return true
			}
			for n := 0; n < value.Len(); n++ {
				if !walk(value.Index(n), depth+1) {
					return false
				}
			}
			return true
		case reflect.Array:
			if diplomaticWeightPlan(typ.Elem()).scalar {
				return true
			}
			for n := 0; n < value.Len(); n++ {
				if !walk(value.Index(n), depth+1) {
					return false
				}
			}
			return true
		case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
			return true
		default:
			return false
		}
	}
	if !walk(reflect.ValueOf(record), 0) {
		return 0, false
	}
	return used, true
}
