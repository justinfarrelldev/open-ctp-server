package rules

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeReadinessImportsActualRawGovernmentHPAndGeneratedDefaultPresence(t *testing.T) {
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
	profile, err := ImportNativeReadiness(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Version != NativeReadinessVersion || len(profile.Governments) != len(runtime.Governments) || len(profile.GovernmentSourceHash) != 64 {
		t.Fatal("actualorderedreadinesssourceclosure", profile)
	}
	row := profile.Governments[0]
	if row.ID != "GOVERNMENT_ANARCHY" || row.SourceIndex != 0 || row.PeaceHP != .5 || row.AlertHP != .8 || row.WarHP != 1 || row.TurnsToNewReadiness != 20 || !row.PeaceHPDeclared || !row.AlertHPDeclared || !row.WarHPDeclared || !row.TurnsDeclared {
		t.Fatalf("sourceDOUBLE/notcentis: %+v", row)
	}
}

func TestNativeReadinessMissingRawGettersAreKnownGeneratedZeroNotMissingMetadata(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "govern.txt"), []byte("GOVERNMENT_FIXTURE {\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runtime := RuntimeRules{Governments: []RuntimeGovernmentDefinition{{ID: "GOVERNMENT_FIXTURE"}}}
	p, err := ImportNativeReadiness(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	row := p.Governments[0]
	if row.PeaceHP != 0 || row.AlertHP != 0 || row.WarHP != 0 || row.TurnsToNewReadiness != 0 || row.PeaceHPDeclared || row.AlertHPDeclared || row.WarHPDeclared || row.TurnsDeclared {
		t.Fatal("generatedsource0 changed/default1orclaimeddeclared", row)
	}
}

func TestNativeReadinessClosedShapePresenceAndSourceOrdinalAdmission(t *testing.T) {
	p := RuntimeNativeReadiness{Version: NativeReadinessVersion, GovernmentSourceHash: strings.Repeat("a", 64), Governments: []NativeReadinessGovernment{{ID: "GOVERNMENT_FIXTURE", SourceIndex: 0}}}
	runtime := RuntimeRules{NativeReadiness: &p, Governments: []RuntimeGovernmentDefinition{{ID: "GOVERNMENT_FIXTURE"}}}
	if err := ValidateNativeReadiness(runtime); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	for _, bad := range []string{strings.Replace(string(raw), `"peace_hp":0`, `"peace_hp":null`, 1), strings.Replace(string(raw), `"peace_hp_declared":false`, `"peace_hp_declared":false,"peace_hp_declared":false`, 1), strings.Replace(string(raw), `"source_index":0`, `"source_index":null`, 1), strings.Replace(string(raw), `"war_hp":0,`, ``, 1), strings.Replace(string(raw), `"version":`, `"unknown":1,"version":`, 1)} {
		var decoded RuntimeNativeReadiness
		if err := json.Unmarshal([]byte(bad), &decoded); err == nil {
			t.Fatal("open/missing/null readiness field admitted", bad)
		}
	}
	for _, kind := range []string{"source-index", "foreign-id", "default-positive", "nan", "version", "source-hash"} {
		copy := p
		copy.Governments = append([]NativeReadinessGovernment(nil), p.Governments...)
		switch kind {
		case "source-index":
			copy.Governments[0].SourceIndex = 1
		case "foreign-id":
			copy.Governments[0].ID = "FOREIGN"
		case "default-positive":
			copy.Governments[0].PeaceHP = .3
		case "nan":
			copy.Governments[0].PeaceHP = math.NaN()
		case "version":
			copy.Version = "bad"
		case "source-hash":
			copy.GovernmentSourceHash = "invalid"
		}
		runtime.NativeReadiness = &copy
		if err := ValidateNativeReadiness(runtime); err == nil {
			t.Fatal("invalid source metadata admitted", kind)
		}
	}
}

func TestNativeReadinessRawDeclaredGetterMustNotBecomeGeneratedZeroOrIgnoreExtraTokens(t *testing.T) {
	dir := t.TempDir()
	runtime := RuntimeRules{Governments: []RuntimeGovernmentDefinition{{ID: "GOVERNMENT_FIXTURE"}}}
	for _, source := range []string{"GOVERNMENT_FIXTURE { ReadyPeaceHP }", "GOVERNMENT_FIXTURE { ReadyPeaceHP .5 .8 }", "GOVERNMENT_FIXTURE { TurnsToNewReadiness }"} {
		if err := os.WriteFile(filepath.Join(dir, "govern.txt"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ImportNativeReadiness(dir, runtime); err == nil {
			t.Fatal("malformed declared rawgetter becameomitted0/truncated", source)
		}
	}
}
