package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestPhysicalQueueAdvertisementPinExplicitClosedAndLegacyOmitted(t *testing.T) {
	runtime := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Production: []RuntimeProduction{{ID: "U", Kind: "unit", Cost: 1}}, Units: []RuntimeUnitDefinition{{ID: "U", Domain: "land", Movement: 1, Health: 1}}}
	legacy, legacyHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("physical_queue_advertisement")) {
		t.Fatal("legacy pin migrated")
	}
	runtime.PhysicalQueueAdvertisementVersion = OriginalPhysicalQueueAdvertisementVersion
	native, nativeHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if nativeHash == legacyHash {
		t.Fatal("physical queue advertisement selection did not change content pin")
	}
	compiled, err := CompileRuntime(native, nativeHash)
	if err != nil || compiled.PhysicalQueueAdvertisementVersion != OriginalPhysicalQueueAdvertisementVersion {
		t.Fatal("explicit physical queue advertisement missing", err)
	}
	for _, prefix := range []string{
		`"physical_queue_advertisement_version":null,`, `"physical_queue_advertisement_version":true,`, `"physical_queue_advertisement_version":1,`, `"physical_queue_advertisement_version":{},`, `"physical_queue_advertisement_version":[],`, `"physical_queue_advertisement_version":"future",`,
		`"physical_queue_advertisement_version":"ctp2-source-independent-physical-queue-v1","physical_queue_advertisement_version":"ctp2-source-independent-physical-queue-v1",`,
		`"physic\u0061l_queue_advertisement_version":"ctp2-source-independent-physical-queue-v1","physical_queue_advertisement_version":"ctp2-source-independent-physical-queue-v1",`,
		`"physical_queue_advertisement_version":"ctp2-source-independent-physical-queue-v1","records":[],`,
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
	if err != nil || old.PhysicalQueueAdvertisementVersion != "" {
		t.Fatal("legacy profile mutated", err)
	}
}
