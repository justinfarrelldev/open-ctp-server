package rules

import (
	"bytes"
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
	versions, ok := cachedRuntimeVersions(cache, definitions, contentHash)
	return versions.economicPipeline, ok
}

// PinnedTerrainWorkVersion returns only the static selector, never a mutable
// runtime or a decision about any nation's terrain work or event history.
func PinnedTerrainWorkVersion(definitions []byte, contentHash string) (string, error) {
	if versions, ok := cachedRuntimeVersions(compiledRulesCache, definitions, contentHash); ok {
		return versions.terrainWork, nil
	}
	r, err := CompileRuntime(definitions, contentHash)
	return r.NativeTerrainWorkVersion, err
}

// ControllerVersions contains only static selectors, never authorization to
// run a callback or use an actor's work.
type ControllerVersions struct{ SourceEvents, Controller string }

func controllerVersions(r *RuntimeRules) ControllerVersions {
	v := ControllerVersions{SourceEvents: r.NativeSourceEventsVersion}
	if r.NativeController != nil {
		v.Controller = r.NativeController.Version
	}
	return v
}

func PinnedControllerVersions(definitions []byte, contentHash string) (ControllerVersions, error) {
	if versions, known := cachedRuntimeVersions(compiledRulesCache, definitions, contentHash); known {
		return versions.controller, nil
	}
	r, err := CompileRuntime(definitions, contentHash)
	return controllerVersions(&r), err
}

type runtimeVersions struct {
	economicPipeline, terrainWork string
	controller                    ControllerVersions
}

func cachedRuntimeVersions(cache *rulesCache[RuntimeRules], definitions []byte, contentHash string) (runtimeVersions, bool) {
	if cache.maxEntries < 1 || len(definitions) > cache.maxBytes {
		return runtimeVersions{}, false
	}
	namespace := rulesCacheNamespace{pin: contentHash, nilInput: definitions == nil}
	cache.mu.RLock()
	entry, exists := cache.entries[namespace][string(definitions)]
	versions := runtimeVersions{controller: controllerVersions(&entry.value), terrainWork: entry.value.NativeTerrainWorkVersion}
	if entry.value.NativeEconomy != nil {
		versions.economicPipeline = entry.value.NativeEconomy.PipelineVersion
	}
	cache.mu.RUnlock()
	return versions, exists
}

//go:generate go run ../../../cmd/runtimeclone

// cloneRuntime owns the closed Go graph without a JSON or reflection round
// trip. The generated conversion guards require regeneration after shape
// changes, including additions to currently scalar-only nested structs.
func cloneRuntime(value RuntimeRules) RuntimeRules {
	return cloneRuntimeRulesOwned(value)
}

// CloneRuntimeRules owns the closed Go rule graph, including non-JSON derived
// fields. It validates no pin, actor, source callback, work CAS or factory; callers
// retain their independent admission and staleness checks.
func CloneRuntimeRules(value RuntimeRules) RuntimeRules { return cloneRuntime(value) }
