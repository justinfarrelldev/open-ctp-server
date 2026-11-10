package rules

import (
	"bytes"
	"reflect"
	"sync"
)

// Rules are immutable game pins, but callers historically own mutable runtime
// slices and canonical bytes. Cache ONLY verified results and return owned copies.
// Key the exact input as well as the claimed pin: a valid hash alone must never
// authorize subsequently corrupted definitions. Whitespace variants may occupy
// separate entries; eviction changes cost, never validation or gameplay results.
const rulesCacheEntries = 16
const rulesCacheInputBytes = 8 << 20

var canonicalRulesCache = newRulesCache[[]byte](rulesCacheEntries, rulesCacheInputBytes, bytes.Clone)
var compiledRulesCache = newRulesCache[RuntimeRules](rulesCacheEntries, rulesCacheInputBytes, cloneRuntime)

type rulesCacheNamespace struct {
	pin      string
	nilInput bool // RawMessage nil encodes null; a non-nil empty message is invalid.
}
type rulesCacheKey struct {
	input     string
	namespace rulesCacheNamespace
}
type rulesCacheEntry[T any] struct {
	value      T
	inputBytes int
}

// rulesCache bounds both entry count and retained input bytes. No invalid
// results or per-game state are retained. Each entry's derived value is
// bounded by its input definitions; oversized definitions still compile normally
// without entering the cache. FIFO avoids a second mutable LRU graph on hot hits.
type rulesCache[T any] struct {
	mu         sync.RWMutex
	misses     sync.Mutex // serialize cold loaders without blocking warm readers
	entries    map[rulesCacheNamespace]map[string]rulesCacheEntry[T]
	order      []rulesCacheKey
	bytes      int
	maxEntries int
	maxBytes   int
	clone      func(T) T
}

func newRulesCache[T any](maxEntries, maxBytes int, clone func(T) T) *rulesCache[T] {
	return &rulesCache[T]{entries: make(map[rulesCacheNamespace]map[string]rulesCacheEntry[T]), maxEntries: maxEntries, maxBytes: maxBytes, clone: clone}
}

func (c *rulesCache[T]) get(input []byte, pin string, load func() (T, error)) (T, error) {
	if len(input) > c.maxBytes || c.maxEntries < 1 {
		return load()
	}
	namespace := rulesCacheNamespace{pin: pin, nilInput: input == nil}
	c.mu.RLock()
	// Go's map lookup compares the complete input bytes, not a claimed digest
	// or a collision-prone abbreviated key. Direct string(input) LOOKUPS do not
	// allocate; copy the immutable key only on insertion. Cryptographic pin
	// verification still occurs in the cold compiler before anything is cached.
	entry, exists := c.entries[namespace][string(input)]
	c.mu.RUnlock()
	if exists {
		return c.clone(entry.value), nil
	}
	c.misses.Lock()
	defer c.misses.Unlock()
	c.mu.RLock()
	entry, exists = c.entries[namespace][string(input)]
	c.mu.RUnlock()
	if !exists {
		// At most one cold loader runs per cache, but warm game requests may
		// continue throughout decoding/compilation. No map lock spans the loader.
		value, err := load()
		if err != nil {
			var zero T
			return zero, err
		}
		c.mu.Lock()
		for len(c.order) >= c.maxEntries || c.bytes+len(input) > c.maxBytes {
			oldest := c.order[0]
			bucket := c.entries[oldest.namespace]
			c.bytes -= bucket[oldest.input].inputBytes
			delete(bucket, oldest.input)
			if len(bucket) == 0 {
				delete(c.entries, oldest.namespace)
			}
			c.order[0] = rulesCacheKey{} // release evicted input even while the backing array survives
			c.order = c.order[1:]
		}
		key := rulesCacheKey{input: string(input), namespace: namespace}
		entry = rulesCacheEntry[T]{value: value, inputBytes: len(input)}
		if c.entries[namespace] == nil {
			c.entries[namespace] = make(map[string]rulesCacheEntry[T])
		}
		c.entries[namespace][key.input] = entry
		c.order = append(c.order, key)
		c.bytes += len(input)
		c.mu.Unlock()
	}
	// Stored graphs never escape. Clone after unlocking: unrelated warm callers
	// need not wait for an owned copy, and evicting an entry cannot invalidate it.
	return c.clone(entry.value), nil
}

// EconomicPipelineVersion reads ONLY static immutable metadata from an EXACT
// fully validated compile-cache entry. No runtime graph or callback escapes;
// actor/world/roster/source/factory admission remains the caller's fresh job.
// Cold, disabled and oversized reads retain the ordinary compiler/error path.
func EconomicPipelineVersion(definitions []byte, contentHash string) (string, error) {
	if version, exists := cachedEconomicPipelineVersion(compiledRulesCache, definitions, contentHash); exists {
		return version, nil
	}
	runtime, err := CompileRuntime(definitions, contentHash)
	if err != nil {
		return "", err
	}
	if runtime.NativeEconomy == nil {
		return "", nil
	}
	return runtime.NativeEconomy.PipelineVersion, nil
}

func cachedEconomicPipelineVersion(cache *rulesCache[RuntimeRules], definitions []byte, contentHash string) (string, bool) {
	if cache.maxEntries < 1 || len(definitions) > cache.maxBytes {
		return "", false
	}
	namespace := rulesCacheNamespace{pin: contentHash, nilInput: definitions == nil}
	cache.mu.RLock()
	entry, exists := cache.entries[namespace][string(definitions)]
	version := ""
	if exists && entry.value.NativeEconomy != nil {
		version = entry.value.NativeEconomy.PipelineVersion
	}
	cache.mu.RUnlock()
	return version, exists
}

// cloneRuntime includes every nested field, including fields added in future.
// A JSON round trip is both substantially slower and incorrect for json:"-"
// fields such as Movement.PolicyConfigured. RuntimeRules is a closed, acyclic,
// exported data model; exhaustive shape/ownership tests guard that contract.
func cloneRuntime(value RuntimeRules) RuntimeRules {
	return cloneRulesValue(reflect.ValueOf(value)).Interface().(RuntimeRules)
}

// Precompute reference-bearing struct fields once. Bulk-copy scalar fields and
// scalar slices: reflecting thousands of individual numeric rule fields would
// otherwise make defensive ownership itself a hot-path cost.
var rulesCloneFields = referenceFields(reflect.TypeOf(RuntimeRules{}))

func referenceFields(root reflect.Type) map[reflect.Type][]int {
	result := make(map[reflect.Type][]int)
	var inspect func(reflect.Type) bool
	inspect = func(typ reflect.Type) bool {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice:
			inspect(typ.Elem())
			return true
		case reflect.Map:
			if typ.Key().Kind() != reflect.String {
				panic("unsupported closed rules map key")
			}
			inspect(typ.Elem())
			return true
		case reflect.Struct:
			if fields, ok := result[typ]; ok {
				return len(fields) > 0
			}
			var fields []int
			for i := 0; i < typ.NumField(); i++ {
				if inspect(typ.Field(i).Type) {
					fields = append(fields, i)
				}
			}
			result[typ] = fields
			return len(fields) > 0
		default:
			return false
		}
	}
	inspect(root)
	return result
}

// Struct copying has already preserved nil fields exactly. Do not allocate or
// reflectively write them again. Nested structs and unknown future kinds stay
// on the existing recursive path; this is not JSON/codec or authority caching.
func rulesReferenceNeedsCopy(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return !value.IsNil()
	default:
		return true
	}
}

func cloneRulesValue(value reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.New(value.Type().Elem())
		next.Elem().Set(cloneRulesValue(value.Elem()))
		return next
	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		switch value.Type().Elem().Kind() {
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Float64:
			// In particular, canonical catalogs are large named []byte slices.
			// Own their backing storage without reflecting every scalar byte.
			reflect.Copy(next, value)
			return next
		case reflect.Struct:
			// Own the entire row array once. Copy scalar fields in bulk, then
			// repair ONLY reference-bearing fields directly in those owned rows;
			// avoid allocating a reflected temporary struct for every record.
			reflect.Copy(next, value)
			fields := rulesCloneFields[value.Type().Elem()]
			for i := 0; i < value.Len() && len(fields) != 0; i++ {
				source, target := value.Index(i), next.Index(i)
				for _, index := range fields {
					field := source.Field(index)
					if rulesReferenceNeedsCopy(field) {
						target.Field(index).Set(cloneRulesValue(field))
					}
				}
			}
			return next
		}
		for i := 0; i < value.Len(); i++ {
			next.Index(i).Set(cloneRulesValue(value.Index(i)))
		}
		return next
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			panic("unsupported closed rules map key")
		}
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		next := reflect.MakeMapWithSize(value.Type(), value.Len())
		iter := value.MapRange()
		key := reflect.New(value.Type().Key()).Elem()
		entry := reflect.New(value.Type().Elem()).Elem()
		for iter.Next() {
			// Reuse iterator destinations instead of allocating reflected key
			// and value temporaries per entry. String keys are immutable just
			// like scalar string struct/slice fields; only the map is mutable.
			key.SetIterKey(iter)
			entry.SetIterValue(iter)
			next.SetMapIndex(key, cloneRulesValue(entry))
		}
		return next
	case reflect.Struct:
		fields := rulesCloneFields[value.Type()]
		var next reflect.Value
		for _, index := range fields {
			field := value.Field(index)
			if !rulesReferenceNeedsCopy(field) {
				continue
			}
			if !next.IsValid() {
				next = reflect.New(value.Type()).Elem()
				next.Set(value)
			}
			next.Field(index).Set(cloneRulesValue(field))
		}
		if !next.IsValid() {
			// No mutable references need repair. The caller copies this value
			// just as it already copies scalar-only structs. A nil slice/map/
			// pointer owns no backing storage; nonnil empty values still do.
			return value
		}
		return next
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Float64:
		return value
	default:
		panic("unsupported closed rules leaf " + value.Type().String())
	}
}
