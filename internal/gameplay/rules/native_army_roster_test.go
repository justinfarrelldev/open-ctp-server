package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestNativeArmyRosterPinExplicitClosedAndLegacyOmitted(t *testing.T) {
	runtime := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Production: []RuntimeProduction{{ID: "U", Kind: "unit", Cost: 1}}, Units: []RuntimeUnitDefinition{{ID: "U", Domain: "land", Movement: 1, Health: 1}}}
	legacy, legacyHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("native_army_roster_version")) {
		t.Fatal("legacy pin migrated")
	}
	runtime.NativePhysicalOrderVersion = NativePhysicalOrderVersion
	runtime.NativeArmyRosterVersion = NativeArmyRosterVersion
	native, nativeHash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if nativeHash == legacyHash {
		t.Fatal("source actor army roster selection did not change content pin")
	}
	compiled, err := CompileRuntime(native, nativeHash)
	if err != nil || compiled.NativeArmyRosterVersion != NativeArmyRosterVersion {
		t.Fatal("explicit source actor army roster missing", err)
	}
	for _, prefix := range []string{
		`"native_army_roster_version":null,`, `"native_army_roster_version":true,`, `"native_army_roster_version":1,`, `"native_army_roster_version":{},`, `"native_army_roster_version":[],`, `"native_army_roster_version":"future",`,
		`"native_army_roster_version":"ctp2-source-actor-armies-v1","native_army_roster_version":"ctp2-source-actor-armies-v1",`,
		`"native_\u0061rmy_roster_version":"ctp2-source-actor-armies-v1","native_army_roster_version":"ctp2-source-actor-armies-v1",`,
		`"native_army_roster_version":"ctp2-source-actor-armies-v1","records":[],`,
	} {
		t.Run(prefix, func(t *testing.T) {
			raw := append([]byte("{"+prefix), legacy[1:]...)
			canonical, err := CanonicalDefinitions(raw)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(canonical)
			if _, err := CompileRuntime(raw, hex.EncodeToString(digest[:])); err == nil {
				t.Fatal("unsupported/ambiguous source actor army roster profile admitted")
			}
		})
	}
	old, err := CompileRuntime(legacy, legacyHash)
	if err != nil || old.NativeArmyRosterVersion != "" {
		t.Fatal("legacy profile mutated", err)
	}
}
