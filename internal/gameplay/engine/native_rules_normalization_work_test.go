package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func TestNativeRulesNormalizationWarmExactPinAvoidsFullDecodeAndOwnsResult(t *testing.T) {
	s := nativeParticipantLifecycleFixture(t)
	pin := s.Rules
	warm := State{Rules: pin}
	if err := normalizeNativeLifecycleRules(&warm); err != nil {
		t.Fatal(err)
	}
	canonical := bytes.Clone(warm.Rules.Definitions)
	allocations := testing.AllocsPerRun(5, func() {
		next := State{Rules: pin}
		if err := normalizeNativeLifecycleRules(&next); err != nil {
			panic(err)
		}
	})
	t.Logf("warm exact native normalization allocations %.0f (runtime RED110)", allocations)
	if allocations > 4 {
		t.Fatalf("warm exact native normalization repeated whole rule decoding/cloning: %.0f allocations", allocations)
	}
	warm.Rules.Definitions[0] = '!'
	next := State{Rules: pin}
	if err := normalizeNativeLifecycleRules(&next); err != nil || !bytes.Equal(next.Rules.Definitions, canonical) {
		t.Fatal("normalized result borrowed memo or caller bytes", err)
	}
	badHash := State{Rules: pin}
	badHash.Rules.ContentHash = strings.Repeat("0", 64)
	if err := normalizeNativeLifecycleRules(&badHash); err == nil {
		t.Fatal("raw-only memo bypassed foreign pin admission")
	}
}
func TestNativeRulesNormalizationMemoBoundsOwnedKeysValuesAndConcurrentReaders(t *testing.T) {
	var cache nativeRuleNormalizationCache
	raw, canonical := []byte("original"), []byte("normalized")
	cache.put(raw, "pin", canonical)
	raw[0] = '!'
	canonical[0] = '!'
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				value, known := cache.get([]byte("original"), "pin")
				if !known || string(value) != "normalized" {
					t.Error("memo borrowed input/output", known, string(value))
					return
				}
				value[0] = '?'
			}
		}()
	}
	wg.Wait()
	for i := 0; i < 12; i++ {
		cache.put([]byte(strings.Repeat(string(rune('a'+i)), 1<<20)), "pin", []byte(strings.Repeat("value", 1<<18)))
	}
	if len(cache.entries) > nativeRulesNormalizationEntries || cache.used > nativeRulesNormalizationBytes {
		t.Fatal("normalization memo unbounded", len(cache.entries), cache.used)
	}
	before := cache.used
	cache.put(make([]byte, nativeRulesNormalizationBytes+1), "oversized", nil)
	if cache.used != before {
		t.Fatal("oversized profile unexpectedly retained")
	}
}

func TestNativeRulesNormalizationExactRawKeyCannotBypassChangedDeclarationAndLegacyBytes(t *testing.T) {
	s := nativeParticipantLifecycleFixture(t)
	original := State{Rules: s.Rules}
	if err := normalizeNativeLifecycleRules(&original); err != nil {
		t.Fatal(err)
	}
	changed := State{Rules: s.Rules}
	changed.Rules.Definitions = bytes.Replace(changed.Rules.Definitions, []byte(`"version":"ctp2-source-native-participant-lifecycle-v1"`), []byte(`"version":"unknown-native-version"`), 1)
	if bytes.Equal(changed.Rules.Definitions, s.Rules.Definitions) {
		t.Fatal("test did not change actual declaration")
	}
	if err := normalizeNativeLifecycleRules(&changed); err == nil {
		t.Fatal("hash-only memo bypassed changed raw declaration")
	}
	legacy := State{Rules: RulesPin{ContentHash: "legacy-do-not-migrate", Definitions: json.RawMessage("{ \"z\": 1, \"a\": 2 }")}}
	want := bytes.Clone(legacy.Rules.Definitions)
	for i := 0; i < 2; i++ {
		if err := normalizeNativeLifecycleRules(&legacy); err != nil || !bytes.Equal(legacy.Rules.Definitions, want) {
			t.Fatal("unselected legacy bytes migrated", err)
		}
	}
}
