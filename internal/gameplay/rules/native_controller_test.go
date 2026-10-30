package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
)

func nativeControllerRuntime(t *testing.T) RuntimeRules {
	t.Helper()
	input := OriginalAIInput{Files: map[string][]byte{
		"UnitBuildLists.txt": []byte(`UNITS {}`), "BuildingBuildLists.txt": []byte(`BUILDINGS {}`), "WonderBuildLists.txt": []byte(`WONDERS {}`), "AdvanceLists.txt": []byte(`ADVANCES {}`), "ImprovementLists.txt": []byte(`IMPROVEMENTS {}`), "BuildListSequences.txt": []byte(`SEQUENCE {}`), "Goals.txt": []byte(`GOAL {}`), "strategies.txt": []byte(`STRATEGY {}`), "personalities.txt": []byte(`MALE { Discovery:Scientist } FEMALE { Discovery:Diplomatic }`), "diplomacyproposal.txt": []byte(`PROPOSAL {}`), "diplomacythreat.txt": []byte(`THREAT {}`), "diplomacy.txt": []byte(`DIPLOMACY {}`),
	}}
	catalog, err := CompileOriginalAI(input)
	if err != nil {
		t.Fatal(err)
	}
	program, err := NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	personalities, err := ImportNativeCivilizationPersonalities([]byte("CIV {\n CIV_PERSONALITY_MALE MALE\n CIV_PERSONALITY_FEMALE FEMALE\n}"), program)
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
	runtime.RandomPolicy = ctp2rng.Version
	runtime.PlayerIndexVersion = OriginalPlayerIndexVersion
	runtime.NativePersonalities = personalities
	runtime.Governments = []RuntimeGovernmentDefinition{{ID: "ANARCHY", Fiscal: &RuntimeGovernmentFiscal{Version: OriginalGovernmentFiscalVersion, MaxScienceRate: .2}}, {ID: "TYRANNY", Fiscal: &RuntimeGovernmentFiscal{Version: OriginalGovernmentFiscalVersion, MaxScienceRate: .5}}}
	runtime.StartAgeID, runtime.EndAgeID = "ONE", "ONE"
	runtime.Ages = []RuntimeAgeDefinition{{ID: "ONE", Index: 0}}
	for i := range runtime.Advances {
		runtime.Advances[i].AgeID = "ONE"
		runtime.Advances[i].SourceIndex = i + 1
	}
	bands := make([]DifficultyAIBand, 5)
	for i := range bands {
		bands[i] = DifficultyAIBand{MinBehind: 1, MaxBehind: 1, MinAhead: 1, MaxAhead: 1}
	}
	runtime.StartingAdvances = &RuntimeStartingAdvances{Version: StartingAdvancePolicyVersion, DifficultyID: "medium", Difficulties: []StartingAdvanceDifficulty{{ID: "medium", MaxHumanAdvances: 1, MaxAIAdvances: 1, Chances: []StartingAdvanceChance{{AdvanceID: runtime.Advances[0].ID, HumanChance: 100, AIChance: 100}}, Effects: &DifficultyEffects{ControllerPolicy: ControllerNeutralDifficultyV1, MinBehind: .5, MaxBehind: 0, MinAhead: 1.5, MaxAhead: 2, Technology: bands, Production: append([]DifficultyAIBand(nil), bands...), Gold: append([]DifficultyAIBand(nil), bands...)}}}}
	minimum := 1
	runtime.Constants.AdvanceChoicesMin = &minimum
	runtime.ResearchOffers = &RuntimeResearchOfferPolicy{Version: OriginalResearchOfferVersion, MinimumChoices: minimum}
	runtime.NativeEconomy = nativeEconomyTestProfile()
	runtime.NativeEconomy.Version = NativeEconomyVersionV2
	for _, g := range runtime.Governments {
		values := map[string]float64{}
		for _, key := range NativeEconomyGovernmentFields() {
			values[key] = 0
		}
		for _, key := range []string{"HomeDefeatDecay", "HomeDefeatCoef", "OverseasDefeatDecay", "OverseasDefeatCoef"} {
			values[key] = 0
		}
		runtime.NativeEconomy.Governments = append(runtime.NativeEconomy.Governments, NativeEconomyGovernment{ID: g.ID, Values: values})
	}
	production := []RuntimeProduction{}
	for _, row := range runtime.Production {
		if row.Kind != "building" && row.Kind != "wonder" {
			production = append(production, row)
		}
	}
	runtime.Production = production
	canonical, hash, err := CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativeController = &RuntimeNativeController{Version: NativeConstructorVersion, Catalog: canonical, CatalogHash: hash, GovernmentOrder: []string{}}
	for _, government := range runtime.Governments {
		runtime.NativeController.GovernmentOrder = append(runtime.NativeController.GovernmentOrder, government.ID)
	}
	return runtime
}

func TestNativeControllerCapabilityClosesActualCatalogAndOwnsCachedSource(t *testing.T) {
	runtime := nativeControllerRuntime(t)
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	program, err := first.NativeController.Program()
	if err != nil || program.ContentHash() != first.NativePersonalities.CatalogHash {
		t.Fatalf("actual program not admitted: %v", err)
	}
	first.NativeController.Catalog[0] = '!'
	first.NativeController.GovernmentOrder = append(first.NativeController.GovernmentOrder, "forged")
	second, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	if second.NativeController.Catalog[0] != '{' || len(second.NativeController.GovernmentOrder) != len(runtime.Governments) {
		t.Fatal("cached native source aliases caller")
	}
	if !bytes.Equal(raw, mustNativeControllerCanonical(t, second)) {
		t.Fatal("native catalog pin changed after cache ownership")
	}
	for _, edit := range []func(*RuntimeRules){
		func(r *RuntimeRules) { r.NativeController.Version = "unknown" },
		func(r *RuntimeRules) { r.NativeController.CatalogHash = r.ContentHash },
		func(r *RuntimeRules) { r.NativePersonalities.Civilizations[0].Male = "MISSING" },
		func(r *RuntimeRules) { r.PlayerIndexVersion = "" },
		func(r *RuntimeRules) { r.RandomPolicy = "" },
		func(r *RuntimeRules) { r.NativeController.GovernmentOrder = []string{"MISSING"} },
		func(r *RuntimeRules) { r.NativeEconomy.Version = NativeEconomyVersion },
		func(r *RuntimeRules) { r.ResearchOffers = nil },
		func(r *RuntimeRules) { r.StartingAdvances.Difficulties[0].Effects = nil },
	} {
		candidate, err := CompileRuntime(raw, hash)
		if err != nil {
			t.Fatal(err)
		}
		edit(&candidate)
		bad, badHash, err := CanonicalRuntimeDefinitions(candidate)
		if err == nil {
			_, err = CompileRuntime(bad, badHash)
		}
		if err == nil {
			t.Fatal("unclosed/foreign native source admitted")
		}
	}
}

func nativeControllerDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func mustNativeControllerCanonical(t *testing.T, runtime RuntimeRules) []byte {
	t.Helper()
	raw, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestNativeControllerCapabilityClosesForeignReferenceDespiteMatchingHashes(t *testing.T) {
	runtime := nativeControllerRuntime(t)
	catalog, err := DecodeOriginalAI(runtime.NativeController.Catalog, runtime.NativeController.CatalogHash)
	if err != nil {
		t.Fatal(err)
	}
	catalog.References = []OriginalAIReference{{Kind: "Advance", IDs: []string{"FOREIGN"}}}
	runtime.NativeController.Catalog, runtime.NativeController.CatalogHash, err = CanonicalOriginalAI(catalog)
	if err != nil {
		t.Fatal(err)
	}
	runtime.NativePersonalities.CatalogHash = runtime.NativeController.CatalogHash
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err == nil {
		t.Fatal("matching hashes authenticated a foreign source reference")
	}
}

func TestNativeControllerCapabilityRejectsAmbiguousDeclarationsAndPreservesLegacy(t *testing.T) {
	runtime := nativeControllerRuntime(t)
	raw := mustNativeControllerCanonical(t, runtime)
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{"null", "{}", `{"version":"unknown"}`, `{"version":"x","version":"x"}`} {
		object["native_controller"] = json.RawMessage(replacement)
		candidate, _ := json.Marshal(object)
		if _, err := CanonicalDefinitions(candidate); err == nil {
			// Canonicalization is not source admission; compilation must still reject.
			canonical, _ := CanonicalDefinitions(candidate)
			badHash := nativeControllerDigest(canonical)
			if _, err := CompileRuntime(canonical, badHash); err == nil {
				t.Fatal("invalid native declaration admitted", replacement)
			}
		}
	}
	var valid map[string]json.RawMessage
	if err := json.Unmarshal(raw, &valid); err != nil {
		t.Fatal(err)
	}
	declaration := string(valid["native_controller"])
	var profile map[string]json.RawMessage
	if err := json.Unmarshal(valid["native_controller"], &profile); err != nil {
		t.Fatal(err)
	}
	// []byte's generic decoder also accepts integer arrays. This source field
	// has exactly one encoding: a canonical-byte base64 string.
	integers := make([]int, len(runtime.NativeController.Catalog))
	for i, value := range runtime.NativeController.Catalog {
		integers[i] = int(value)
	}
	profile["catalog"], _ = json.Marshal(integers)
	invalidProfile, _ := json.Marshal(profile)
	valid["native_controller"] = invalidProfile
	wrongShape, _ := json.Marshal(valid)
	canonical, err := CanonicalDefinitions(wrongShape)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(wrongShape, nativeControllerDigest(canonical)); err == nil {
		t.Fatal("source catalog accepted integer-array encoding")
	}
	for _, malformed := range []string{
		strings.Replace(string(raw), `"native_controller":`, `"native_controller":`+declaration+`,"native_controller":`, 1),
		strings.Replace(string(raw), `"native_controller":`, `"Native_Controller":`, 1),
		strings.Replace(string(raw), `"native_controller":`, `"native_\u0063ontroller":`+declaration+`,"native_controller":`, 1),
		`{"records":[],"native_controller":` + declaration + `}`,
	} {
		canonical, err := CanonicalDefinitions([]byte(malformed))
		if err != nil {
			continue
		}
		if _, err := CompileRuntime([]byte(malformed), nativeControllerDigest(canonical)); err == nil {
			t.Fatalf("ambiguous original native opt-in admitted: %.100s", malformed)
		}
	}
	runtime.NativeController = nil
	legacy := mustNativeControllerCanonical(t, runtime)
	if bytes.Contains(legacy, []byte(`"native_controller"`)) {
		t.Fatal("nil legacy capability serialized")
	}
}
