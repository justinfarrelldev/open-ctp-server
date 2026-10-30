package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func nativePersonalityFixture(t *testing.T) (*OriginalAIProgram, []byte) {
	t.Helper()
	input := originalAIInputFixture()
	input.Files["personalities.txt"] = append(input.Files["personalities.txt"], []byte("\nPERSONALITY_FEMALE { Discovery:Diplomatic }")...)
	program, err := NewOriginalAIProgram(mustOriginalAI(t, input))
	if err != nil {
		t.Fatal(err)
	}
	return program, []byte(`ZETA {
 CIV_PERSONALITY_MALE "PERSONALITY_ROOT"
 CIV_PERSONALITY_FEMALE "PERSONALITY_FEMALE"
 CIV_COUNTRY SOME_COUNTRY
 }
 ALPHA {
 CIV_PERSONALITY_MALE "PERSONALITY_FEMALE"
 CIV_PERSONALITY_FEMALE "PERSONALITY_ROOT"
 }`)
}

func TestNativePersonalityAssignmentUsesExactCivilizationAndExplicitGender(t *testing.T) {
	program, raw := nativePersonalityFixture(t)
	profile, err := ImportNativeCivilizationPersonalities(raw, program)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if profile.Version != NativeCivilizationPersonalitiesVersion || profile.CatalogHash != program.ContentHash() || profile.SourceHash != hex.EncodeToString(sum[:]) || len(profile.Civilizations) != 2 || profile.Civilizations[0].ID != "ALPHA" {
		t.Fatalf("unbound source mapping: %+v", profile)
	}
	for _, tc := range []struct{ civ, gender, want string }{{"ZETA", "male", "PERSONALITY_ROOT"}, {"ZETA", "female", "PERSONALITY_FEMALE"}, {"ALPHA", "male", "PERSONALITY_FEMALE"}, {"ALPHA", "female", "PERSONALITY_ROOT"}} {
		if got, ok := profile.Personality(tc.civ, tc.gender); !ok || got != tc.want {
			t.Fatalf("%+v: got %q %v", tc, got, ok)
		}
	}
	for _, tc := range [][2]string{{"ZETA", ""}, {"ZETA", "unknown"}, {"missing", "male"}, {"zeta", "male"}} {
		if _, ok := profile.Personality(tc[0], tc[1]); ok {
			t.Fatal("invented missing identity/gender", tc)
		}
	}
}

func TestNativePersonalityImportRejectsMissingDuplicateAndForeignReferences(t *testing.T) {
	p, _ := nativePersonalityFixture(t)
	for _, raw := range []string{
		`A {
 CIV_PERSONALITY_MALE "PERSONALITY_ROOT"
 }`,
		`A {
 CIV_PERSONALITY_MALE "PERSONALITY_ROOT"
 CIV_PERSONALITY_MALE "PERSONALITY_FEMALE"
 CIV_PERSONALITY_FEMALE "PERSONALITY_ROOT"
 }`,
		`A {
 CIV_PERSONALITY_MALE "missing"
 CIV_PERSONALITY_FEMALE "PERSONALITY_ROOT"
 }`,
		`A {
 CIV_PERSONALITY_MALE "PERSONALITY_ROOT"
 CIV_PERSONALITY_FEMALE "PERSONALITY_ROOT"
 }
 A {
 CIV_PERSONALITY_MALE "PERSONALITY_ROOT"
 CIV_PERSONALITY_FEMALE "PERSONALITY_ROOT"
 }`,
	} {
		if _, err := ImportNativeCivilizationPersonalities([]byte(raw), p); err == nil {
			t.Fatal("bad source admitted", raw)
		}
	}
	if _, err := ImportNativeCivilizationPersonalities([]byte(`A {}`), nil); err == nil {
		t.Fatal("missing program admitted")
	}
}

func TestNativePersonalitiesRuntimeClosedVersionPinsLegacyAndCacheOwnership(t *testing.T) {
	program, raw := nativePersonalityFixture(t)
	profile, err := ImportNativeCivilizationPersonalities(raw, program)
	if err != nil {
		t.Fatal(err)
	}
	set, err := ServerOwnedSyntheticRuleset()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := CompileRuntime(set.CanonicalJSON, set.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	legacy, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil || bytes.Contains(legacy, []byte("native_personalities")) {
		t.Fatal("legacy acquired source assignment", err)
	}
	runtime.NativePersonalities = profile
	definitions, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := CompileRuntime(definitions, hash)
	if err != nil {
		t.Fatal(err)
	}
	restored.NativePersonalities.Civilizations[0].Male = "tampered"
	again, err := CompileRuntime(definitions, hash)
	if err != nil || again.NativePersonalities.Civilizations[0].Male != "PERSONALITY_FEMALE" {
		t.Fatal("source assignment aliases compiled cache", err)
	}
	encoded, _ := json.Marshal(profile)
	for _, replace := range []struct{ old, new string }{
		{`"version":"` + NativeCivilizationPersonalitiesVersion + `"`, `"version":"future"`},
		{`"catalog_hash":"` + program.ContentHash() + `"`, `"catalog_hash":null`},
		{`"male":"PERSONALITY_FEMALE"`, `"male":"PERSONALITY_FEMALE","male":"PERSONALITY_ROOT"`},
		{`"female":"PERSONALITY_ROOT"`, `"unknown":"PERSONALITY_ROOT"`},
	} {
		bad := bytes.Replace(encoded, []byte(replace.old), []byte(replace.new), 1)
		var value RuntimeNativePersonalities
		if err := json.Unmarshal(bad, &value); err == nil {
			t.Fatal("open/null/duplicate unsupported source assignment", string(bad))
		}
	}
}
