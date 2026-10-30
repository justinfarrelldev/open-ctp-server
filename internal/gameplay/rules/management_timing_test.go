package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestManagementTimingPinExplicitClosedAndLegacyOmitted(t *testing.T) {
	runtime := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Production: []RuntimeProduction{{ID: "U", Kind: "unit", Cost: 1}}, Units: []RuntimeUnitDefinition{{ID: "U", Domain: "land", Movement: 1, Health: 1}}}
	legacy, legacyHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("management_timing")) {
		t.Fatal("legacy pin migrated")
	}
	runtime.ManagementTimingVersion = OriginalManagementTimingVersion
	native, nativeHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if nativeHash == legacyHash {
		t.Fatal("timing selection did not change content pin")
	}
	compiled, err := CompileRuntime(native, nativeHash)
	if err != nil || compiled.ManagementTimingVersion != OriginalManagementTimingVersion {
		t.Fatal("explicit timing missing", err)
	}
	for _, prefix := range []string{
		`"management_timing_version":null,`, `"management_timing_version":true,`, `"management_timing_version":1,`, `"management_timing_version":{},`, `"management_timing_version":[],`, `"management_timing_version":"future",`,
		`"management_timing_version":"ctp2-source-management-timing-v1","management_timing_version":"ctp2-source-management-timing-v1",`,
		`"manag\u0065ment_timing_version":"ctp2-source-management-timing-v1","management_timing_version":"ctp2-source-management-timing-v1",`,
		`"management_timing_version":"ctp2-source-management-timing-v1","records":[],`,
	} {
		t.Run(prefix, func(t *testing.T) {
			raw := append([]byte("{"+prefix), legacy[1:]...)
			canonical, err := CanonicalDefinitions(raw)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(canonical)
			if _, err := CompileRuntime(raw, hex.EncodeToString(digest[:])); err == nil {
				t.Fatal("unsupported/ambiguous timing profile admitted")
			}
		})
	}
	old, err := CompileRuntime(legacy, legacyHash)
	if err != nil || old.ManagementTimingVersion != "" {
		t.Fatal("legacy profile mutated", err)
	}
}
