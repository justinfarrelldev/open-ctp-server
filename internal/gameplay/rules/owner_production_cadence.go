package rules

// OwnerProductionCadenceVersion separates payment, owner-end stock funding and
// next owner-begin completion. It does not authorize native source callbacks.
const OwnerProductionCadenceVersion = "ctp2-owner-production-cadence-v1"

// ProductionTimingVersion returns static metadata from an EXACT validated pin.
// No mutable rules graph, actor/world/source/factory authority escapes. Cold or
// disabled-cache reads retain the ordinary compiler/error path.
func ProductionTimingVersion(definitions []byte, contentHash string) (string, error) {
	if version, known := cachedProductionTimingVersion(compiledRulesCache, definitions, contentHash); known {
		return version, nil
	}
	runtime, err := CompileRuntime(definitions, contentHash)
	if err != nil {
		return "", err
	}
	return runtime.ProductionTimingVersion, nil
}
func cachedProductionTimingVersion(cache *rulesCache[RuntimeRules], definitions []byte, contentHash string) (string, bool) {
	if cache.maxEntries < 1 || len(definitions) > cache.maxBytes {
		return "", false
	}
	namespace := rulesCacheNamespace{pin: contentHash, nilInput: definitions == nil}
	cache.mu.RLock()
	entry, known := cache.entries[namespace][string(definitions)]
	version := ""
	if known {
		version = entry.value.ProductionTimingVersion
	}
	cache.mu.RUnlock()
	return version, known
}
