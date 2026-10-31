package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// UnitData::EndTurn uses these exact ConstDB doubles, including known zero.
func TestNativeTurnConstantsPreserveRawHealDoublesAndRejectMissingShapes(t *testing.T) {
	for _, raw := range []string{"CITY_HEAL_RATE 0.2\nNORMAL_HEAL_RATE 0.1", "CITY_HEAL_RATE 0\nNORMAL_HEAL_RATE 0.125"} {
		p, err := CompileNativeTurnConstants([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if p.Version != NativeTurnConstantsVersion || len(p.SourceSHA256) != 64 || p.NormalHealRate == 0 {
			t.Fatal(p)
		}
		encoded, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var decoded RuntimeNativeTurnConstants
		if err := json.Unmarshal(encoded, &decoded); err != nil || decoded != *p {
			t.Fatal(decoded, err)
		}
	}
	for _, raw := range []string{"", "CITY_HEAL_RATE 0.2", "NORMAL_HEAL_RATE 0.1", "CITY_HEAL_RATE 0.2\nCITY_HEAL_RATE 0.3\nNORMAL_HEAL_RATE 0.1", "CITY_HEAL_RATE NaN\nNORMAL_HEAL_RATE 0.1", "CITY_HEAL_RATE -0.1\nNORMAL_HEAL_RATE 0.1", "CITY_HEAL_RATE { 0.2 }\nNORMAL_HEAL_RATE 0.1"} {
		if _, err := CompileNativeTurnConstants([]byte(raw)); err == nil {
			t.Fatal("missing/malformed source became zero/default", raw)
		}
	}
}
func TestNativeTurnConstantsStrictOptionalProfileAndOwnedRuntime(t *testing.T) {
	p, err := CompileNativeTurnConstants([]byte("CITY_HEAL_RATE 0.2\nNORMAL_HEAL_RATE 0.1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`null`, `{}`, `{"version":"ctp2-source-turn-constants-v1","source_sha256":"` + strings.Repeat("a", 64) + `","city_heal_rate":0.2,"normal_heal_rate":null}`, `{"version":"ctp2-source-turn-constants-v1","source_sha256":"` + strings.Repeat("a", 64) + `","city_heal_rate":0.2,"normal_heal_rate":0.1,"normal_heal_rate":0.3}`} {
		var got RuntimeNativeTurnConstants
		if err := json.Unmarshal([]byte(raw), &got); err == nil {
			t.Fatal("unclosed native constants", raw)
		}
	}
	p.NormalHealRate = math.Inf(1)
	if err := ValidateNativeTurnConstants(p); err == nil {
		t.Fatal("nonfinite heal admitted")
	}
}
func TestNativeTurnConstantsRuntimePinOwnershipAndLegacyOmission(t *testing.T) {
	runtime := nativePartyBindingRuntime(t)
	legacy, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(legacy, []byte("native_turn_constants")) {
		t.Fatal("legacy acquired heal constants")
	}
	runtime.NativeTurnConstants, err = CompileNativeTurnConstants([]byte("CITY_HEAL_RATE 0\nNORMAL_HEAL_RATE .125"))
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	first.NativeTurnConstants.NormalHealRate = 999
	second, err := CompileRuntime(raw, hash)
	if err != nil || second.NativeTurnConstants.NormalHealRate != .125 || second.NativeTurnConstants.CityHealRate != 0 {
		t.Fatal(second.NativeTurnConstants, err)
	}
	for _, change := range [][2]string{{`"native_turn_constants":{`, `"native_turn_constants":null,"native_turn_constants":{`}, {`"native_turn_constants":{`, `"Native_turn_constants":{`}, {`"normal_heal_rate":0.125`, `"normal_heal_rate":null`}, {`"normal_heal_rate":0.125`, `"normal_heal_rate":0.125,"extra":true`}} {
		bad := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(raw, bad) {
			t.Fatal("fixture did not alter rules", change)
		}
		canonical, err := CanonicalDefinitions(bad)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(canonical)
		if _, err := CompileRuntime(bad, hex.EncodeToString(sum[:])); err == nil {
			t.Fatal("invalid root profile admitted", change)
		}
	}
}

func TestNativeTurnConstantsSelectedSourceLiterals(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("select source installation")
	}
	raw, err := os.ReadFile(filepath.Join(root, "ctp2_data/default/gamedata/Const.txt"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := CompileNativeTurnConstants(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.CityHealRate != 1.0 || p.NormalHealRate != 0.1 {
		t.Fatal("selected source literal rates changed", p)
	}
}
