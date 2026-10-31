package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeInfectionImportsActualSourceConstantsOnlyExplicitPipeline(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected installation required")
	}
	dir := filepath.Join(root, "ctp2_data/default/gamedata")
	db, err := LoadRetailRulesFromDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(db)
	p, err := ImportNativeEconomicPipeline(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	infection := p.Infection
	if infection == nil || infection.Version != NativeEconomicInfectionVersion || infection.BioTurns != 5 || infection.NanoTurns != 5 || infection.BioUnhappiness != -5 || infection.BioSpreadChance != .3 || infection.NanoSpreadChance != .2 || infection.NanoBuildingKillPercentage != .3 || infection.PlagueKillPercentage != .2 {
		t.Fatalf("actual sourceinfection constants: %+v", infection)
	}
	old, err := ImportNativeEconomyV2(dir, runtime)
	if err != nil || old.Infection != nil {
		t.Fatal("oldv2 upgraded", err)
	}
}

func TestNativeInfectionClosedNewRawProfileEncoding(t *testing.T) {
	p := NativeEconomicInfection{Version: NativeEconomicInfectionVersion, BioTurns: 5, NanoTurns: 5, BioUnhappiness: -5, BioSpreadChance: .3, NanoSpreadChance: .2, NanoBuildingKillPercentage: .3, PlagueKillPercentage: .2}
	raw, _ := json.Marshal(p)
	for _, bad := range []string{"null", strings.Replace(string(raw), `"bio_turns":5`, `"bio_turns":null`, 1), strings.Replace(string(raw), `"bio_turns":5,`, ``, 1), strings.Replace(string(raw), `"nano_turns":5`, `"nano_turns":5,"nano_turns":5`, 1), strings.Replace(string(raw), `"version":`, `"unknown":1,"version":`, 1)} {
		var next NativeEconomicInfection
		if err := json.Unmarshal([]byte(bad), &next); err == nil {
			t.Fatal("missing/null/ambiguous new raw infection profile", bad)
		}
	}
}

func TestNativeInfectionRepeatedEconomyEnvelopeCannotEraseNewMetadata(t *testing.T) {
	runtime := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Production: []RuntimeProduction{{ID: "U", Kind: "unit", Cost: 1}}, Units: []RuntimeUnitDefinition{{ID: "U", Domain: "land", Movement: 1, Health: 1}}}
	legacy, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	profile := nativeEconomyTestProfile()
	profile.Infection = &NativeEconomicInfection{Version: NativeEconomicInfectionVersion}
	profileRaw, _ := json.Marshal(profile)
	for _, prefix := range []string{`"native_economy":{"infection":null},"native_economy":null,`, `"native_economy":{"infection":{}},"native_economy":null,`, `"native_economy":` + string(profileRaw) + `,"native_economy":null,`} {
		raw := append([]byte("{"+prefix), legacy[1:]...)
		canonical, err := CanonicalDefinitions(raw)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(canonical)
		if _, err := CompileRuntime(raw, hex.EncodeToString(sum[:])); err == nil {
			t.Fatal("new raw infection erased by duplicate legacy envelope")
		}
	}
}
