package engine

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeRulesNormalizationMemoFIFOAndAggregateByteBudget(t *testing.T) {
	var cache nativeRuleNormalizationCache
	for _, key := range []string{"a", "b", "c", "d"} {
		cache.put([]byte(key), "pin", []byte("result-"+key))
	}
	if len(cache.entries) != 4 {
		t.Fatal("four distinct small keys not retained")
	}
	if _, ok := cache.get([]byte("a"), "pin"); !ok {
		t.Fatal("expected oldest key")
	}
	cache.put([]byte("a"), "pin", []byte("replacement-must-not-publish"))
	cache.put([]byte("e"), "pin", []byte("result-e"))
	if _, ok := cache.get([]byte("a"), "pin"); ok {
		t.Fatal("duplicate/hit changed FIFO order or fifth entry did not evict")
	}
	if got, ok := cache.get([]byte("e"), "pin"); !ok || string(got) != "result-e" {
		t.Fatal("newest FIFO key missing")
	}
	var large nativeRuleNormalizationCache
	large.put([]byte(strings.Repeat("a", 3<<20)), "pin-a", []byte(strings.Repeat("b", 3<<20)))
	large.put([]byte(strings.Repeat("c", 3<<20)), "pin-b", []byte(strings.Repeat("d", 3<<20)))
	if len(large.entries) != 1 || large.used > nativeRulesNormalizationBytes {
		t.Fatal("aggregate byte budget did not evict below entry bound")
	}
}

func TestNativeRulesNormalizationPreservesNilEmptyLegacyAndNeverCachesErrors(t *testing.T) {
	for _, raw := range [][]byte{nil, {}, []byte("null"), []byte("[]"), []byte(" { \"z\":1, \"a\":2 } ")} {
		original := bytes.Clone(raw)
		for n := 0; n < 2; n++ {
			state := State{Rules: RulesPin{ContentHash: "unselected-legacy-shape", Definitions: raw}}
			if err := normalizeNativeLifecycleRules(&state); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(state.Rules.Definitions, original) || (state.Rules.Definitions == nil) != (raw == nil) {
				t.Fatal("memo migrated/repaired legacy bytes or nil/empty representation")
			}
		}
	}
	malformed := []byte(`{"native_controller":`)
	for n := 0; n < 2; n++ {
		state := State{Rules: RulesPin{ContentHash: "malformed-must-not-cache", Definitions: malformed}}
		if err := normalizeNativeLifecycleRules(&state); err == nil {
			t.Fatal("malformed first/repeated input bypassed admission")
		}
	}
	nativeRulesNormalizationMemo.mu.RLock()
	defer nativeRulesNormalizationMemo.mu.RUnlock()
	for _, entry := range nativeRulesNormalizationMemo.entries {
		if bytes.Equal(entry.raw, malformed) {
			t.Fatal("normalizer retained failed admission")
		}
	}
}
