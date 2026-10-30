package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestFoundingHistoryIsExplicitFreshClosedVersionAndLegacyOmission(t *testing.T) {
	rt := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "Land", Movement: 100, Health: 1}, Units: []RuntimeUnitDefinition{{ID: "settler", Domain: "Land", Movement: 100, Health: 1}}, Production: []RuntimeProduction{{ID: "settler", Kind: "unit", Cost: 1}}}
	legacy, _, err := CanonicalRuntimeDefinitions(rt)
	if err != nil || bytes.Contains(legacy, []byte("founding_history")) {
		t.Fatal("legacy silently gained body history", err)
	}
	rt.FoundingHistoryVersion = OriginalFoundingHistoryVersion
	raw, hash, err := CanonicalRuntimeDefinitions(rt)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := CompileRuntime(raw, hash)
	if err != nil || decoded.FoundingHistoryVersion != OriginalFoundingHistoryVersion {
		t.Fatal("new profile lost pin/restart", err)
	}
	for _, bad := range []string{`null`, `"future"`, `1`} {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		fields["founding_history_version"] = json.RawMessage(bad)
		encoded, _ := json.Marshal(fields)
		sum := sha256.Sum256(encoded)
		if _, err := CompileRuntime(encoded, hex.EncodeToString(sum[:])); err == nil {
			t.Fatal("invalid founding activation admitted", bad)
		}
	}
	if ProjectRetailRuntime(RetailRules{}).FoundingHistoryVersion != "" {
		t.Fatal("ordinary importer silently enabled fresh-only history")
	}
}
