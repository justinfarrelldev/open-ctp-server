package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestNativePhysicalQueuePinExplicitClosedAndLegacyOmitted(t *testing.T) {
	runtime := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Production: []RuntimeProduction{{ID: "U", Kind: "unit", Cost: 1}}, Units: []RuntimeUnitDefinition{{ID: "U", Domain: "land", Movement: 1, Health: 1}}}
	legacy, legacyHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("native_physical_queue_version")) {
		t.Fatal("legacy pin migrated")
	}
	runtime.NativePhysicalOrderVersion = NativePhysicalOrderVersion
	runtime.NativePhysicalQueueVersion = NativePhysicalQueueVersion
	native, nativeHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if nativeHash == legacyHash {
		t.Fatal("physical queue advertisement selection did not change content pin")
	}
	compiled, err := CompileRuntime(native, nativeHash)
	if err != nil || compiled.NativePhysicalQueueVersion != NativePhysicalQueueVersion {
		t.Fatal("explicit physical queue advertisement missing", err)
	}
	for _, prefix := range []string{
		`"native_physical_queue_version":null,`, `"native_physical_queue_version":true,`, `"native_physical_queue_version":1,`, `"native_physical_queue_version":{},`, `"native_physical_queue_version":[],`, `"native_physical_queue_version":"future",`,
		`"native_physical_queue_version":"ctp2-source-physical-queue-binding-v1","native_physical_queue_version":"ctp2-source-physical-queue-binding-v1",`,
		`"native_physic\u0061l_queue_version":"ctp2-source-physical-queue-binding-v1","native_physical_queue_version":"ctp2-source-physical-queue-binding-v1",`,
		`"native_physical_queue_version":"ctp2-source-physical-queue-binding-v1","records":[],`,
	} {
		t.Run(prefix, func(t *testing.T) {
			raw := append([]byte("{"+prefix), legacy[1:]...)
			canonical, err := CanonicalDefinitions(raw)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(canonical)
			if _, err := CompileRuntime(raw, hex.EncodeToString(digest[:])); err == nil {
				t.Fatal("unsupported/ambiguous physical queue advertisement profile admitted")
			}
		})
	}
	old, err := CompileRuntime(legacy, legacyHash)
	if err != nil || old.NativePhysicalQueueVersion != "" {
		t.Fatal("legacy profile mutated", err)
	}
}
