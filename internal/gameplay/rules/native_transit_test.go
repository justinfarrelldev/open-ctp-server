package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestNativeTransitPinExplicitClosedAndLegacyOmitted(t *testing.T) {
	runtime := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Production: []RuntimeProduction{{ID: "U", Kind: "unit", Cost: 1}}, Units: []RuntimeUnitDefinition{{ID: "U", Domain: "land", Movement: 1, Health: 1}}}
	legacy, legacyHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("native_transit_version")) {
		t.Fatal("legacy pin migrated")
	}
	runtime.NativePhysicalOrderVersion = NativePhysicalOrderVersion
	runtime.NativeTransitVersion = NativeTransitVersion
	native, nativeHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if nativeHash == legacyHash {
		t.Fatal("native unit transit selection did not change content pin")
	}
	compiled, err := CompileRuntime(native, nativeHash)
	if err != nil || compiled.NativeTransitVersion != NativeTransitVersion {
		t.Fatal("explicit native unit transit missing", err)
	}
	for _, prefix := range []string{
		`"native_transit_version":null,`, `"native_transit_version":true,`, `"native_transit_version":1,`, `"native_transit_version":{},`, `"native_transit_version":[],`, `"native_transit_version":"future",`,
		`"native_transit_version":"ctp2-source-unit-transit-v1","native_transit_version":"ctp2-source-unit-transit-v1",`,
		`"native_tra\u006esit_version":"ctp2-source-unit-transit-v1","native_transit_version":"ctp2-source-unit-transit-v1",`,
		`"native_transit_version":"ctp2-source-unit-transit-v1","records":[],`,
	} {
		t.Run(prefix, func(t *testing.T) {
			raw := append([]byte("{"+prefix), legacy[1:]...)
			canonical, err := CanonicalDefinitions(raw)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(canonical)
			if _, err := CompileRuntime(raw, hex.EncodeToString(digest[:])); err == nil {
				t.Fatal("unsupported/ambiguous native unit transit profile admitted")
			}
		})
	}
	old, err := CompileRuntime(legacy, legacyHash)
	if err != nil || old.NativeTransitVersion != "" {
		t.Fatal("legacy profile mutated", err)
	}
}
