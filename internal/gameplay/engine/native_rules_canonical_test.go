package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func reversedNativeRuleKeys(t *testing.T, raw []byte) []byte {
	t.Helper()
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	var out bytes.Buffer
	out.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			out.WriteByte(',')
		}
		name, _ := json.Marshal(key)
		out.Write(name)
		out.WriteByte(':')
		out.Write(fields[key])
	}
	out.WriteByte('}')
	return out.Bytes()
}
func TestNativeLifecycleCanonicalRulesStableWithoutChangingCallerOrOldProfiles(t *testing.T) {
	native := nativeProgressFixture(t)
	raw, err := CanonicalStateJSON(native)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := GameplayArtifactHash(native, nil)
	if err != nil {
		t.Fatal(err)
	}
	reordered := native
	reordered.Rules.Definitions = reversedNativeRuleKeys(t, native.Rules.Definitions)
	borrowed := append([]byte(nil), reordered.Rules.Definitions...)
	after, err := CanonicalStateJSON(reordered)
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatal("selected source lifecycle embedded rule bytes changed with storage key order", err)
	}
	again, err := GameplayArtifactHash(reordered, nil)
	if err != nil || again != hash {
		t.Fatal("selected native artifact hash changed with storage key order", hash, again, err)
	}
	if !bytes.Equal(borrowed, reordered.Rules.Definitions) {
		t.Fatal("normalization modified borrowed caller rules")
	}
	// NativeConstructorVersion is an already pinned older profile, not the new
	// source lifecycle. Legacy/unselected rules preserve their existing raw order.
	legacy := nativeParticipantConstructorFixture(t)
	legacy, err = ConstructNativeParticipant(context.Background(), legacy, NativeParticipantSetup{PlayerID: "human", NationID: "nation-human", CivilizationID: "CIV", NativeIndex: 1, Controller: ControllerHuman})
	if err != nil {
		t.Fatal(err)
	}
	original := append([]byte(nil), legacy.Rules.Definitions...)
	legacy.Rules.Definitions = reversedNativeRuleKeys(t, original)
	old, err := CanonicalStateJSON(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(old, legacy.Rules.Definitions) {
		t.Fatal("old constructor pin silently canonicalized")
	}
	oldHash, _ := GameplayArtifactHash(legacy, nil)
	legacy.Rules.Definitions = original
	natural, err := CanonicalStateJSON(legacy)
	if err != nil {
		t.Fatal(err)
	}
	naturalHash, _ := GameplayArtifactHash(legacy, nil)
	if bytes.Equal(old, natural) || oldHash == naturalHash {
		t.Fatal("legacy historical byte/hash behavior silently migrated")
	}
	for _, bad := range []string{"hash", "profile", "malformed"} {
		corrupted := native
		switch bad {
		case "hash":
			corrupted.Rules.ContentHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		case "profile":
			r, err := rules.CompileRuntime(native.Rules.Definitions, native.Rules.ContentHash)
			if err != nil {
				t.Fatal(err)
			}
			r.NativeController.Version = "unsupported"
			var err2 error
			corrupted.Rules.Definitions, corrupted.Rules.ContentHash, err2 = rules.CanonicalRuntimeDefinitions(r)
			if err2 != nil {
				t.Fatal(err2)
			}
		case "malformed":
			corrupted.Rules.Definitions = []byte(`{"native_controller":`)
		}
		if _, err := CanonicalStateJSON(corrupted); err == nil {
			t.Fatal("normalizer repaired invalid native pin", bad)
		}
	}
}
