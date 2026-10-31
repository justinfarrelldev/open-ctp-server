package rules

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeUnitLifecyclePollutionActualSourceImportGeneratedDefaultsAndClosure(t *testing.T) {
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
	p, err := ImportNativeUnitLifecyclePollution(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != NativeUnitLifecyclePollutionVersion || len(p.Units) != len(runtime.Units) || len(p.UnitsSourceHash) != 64 {
		t.Fatal("actualunitcatalog/sourceclosure", p)
	}
	for i, row := range p.Units {
		if row.SourceIndex != i || row.LaunchPollution != 0 || row.DeathPollution != 0 || row.LaunchDeclared || row.DeathDeclared {
			t.Fatal("selectedactualsourcecurrentlyomitsboth/generated0notbool1", row)
		}
	}
}

func TestNativeUnitLifecyclePollutionRawAmountsPresenceAndSourceOrderNotBoolOrLaunchDeathAlias(t *testing.T) {
	dir := t.TempDir()
	source := []byte("UNIT_Z {\nLaunchPollution 100\nDeathPollution 7\n}\nUNIT_A {\nLaunchPollution 0\nDeathPollution -9\n}\nUNIT_EMPTY {}\n")
	if err := os.WriteFile(filepath.Join(dir, "Units.txt"), source, 0600); err != nil {
		t.Fatal(err)
	}
	runtime := RuntimeRules{Units: []RuntimeUnitDefinition{{ID: "UNIT_A"}, {ID: "UNIT_EMPTY"}, {ID: "UNIT_Z"}}}
	p, err := ImportNativeUnitLifecyclePollution(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	z, a, empty := p.Units[0], p.Units[1], p.Units[2]
	if z.ID != "UNIT_Z" || z.LaunchPollution != 100 || z.DeathPollution != 7 || !z.LaunchDeclared || !z.DeathDeclared || a.ID != "UNIT_A" || a.LaunchPollution != 0 || a.DeathPollution != -9 || !a.LaunchDeclared || !a.DeathDeclared || empty.ID != "UNIT_EMPTY" || empty.LaunchDeclared || empty.DeathDeclared || empty.LaunchPollution != 0 || empty.DeathPollution != 0 {
		t.Fatal("rawsigned/presence/sourceorderedsemanticcontractlost", p)
	}
	for _, body := range []string{"UNIT_Z { LaunchPollution 2147483648 }", "UNIT_Z { DeathPollution -2147483649 }", "UNIT_Z {\nDeathPollution 1\nDeathPollution 2\n}", "UNIT_Z { LaunchPollution }", "UNIT_Z { LaunchPollution 100 7 }"} {
		if err := os.WriteFile(filepath.Join(dir, "Units.txt"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ImportNativeUnitLifecyclePollution(dir, RuntimeRules{Units: []RuntimeUnitDefinition{{ID: "UNIT_Z"}}}); err == nil {
			t.Fatal("rawoverflow/duplicate admitted", body)
		}
	}
}

func TestNativeUnitLifecyclePollutionClosedRequiredShapeAndHeaderValidation(t *testing.T) {
	p := RuntimeNativeUnitLifecyclePollution{Version: NativeUnitLifecyclePollutionVersion, UnitsSourceHash: strings.Repeat("a", 64), Units: []NativeUnitLifecyclePollution{{ID: "UNIT_FIXTURE", SourceIndex: 0}}}
	runtime := RuntimeRules{Units: []RuntimeUnitDefinition{{ID: "UNIT_FIXTURE"}}, NativeUnitLifecyclePollution: &p}
	if err := ValidateNativeUnitLifecyclePollution(runtime); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	for _, bad := range []string{strings.Replace(string(raw), `"launch_pollution":0`, `"launch_pollution":null`, 1), strings.Replace(string(raw), `"death_declared":false`, `"death_declared":false,"death_declared":false`, 1), strings.Replace(string(raw), `"source_index":0`, `"source_index":null`, 1), strings.Replace(string(raw), `"death_pollution":0,`, ``, 1), strings.Replace(string(raw), `"version":`, `"unknown":1,"version":`, 1)} {
		var decoded RuntimeNativeUnitLifecyclePollution
		if err := json.Unmarshal([]byte(bad), &decoded); err == nil {
			t.Fatal("ambiguous/null/open field admitted", bad)
		}
	}
	for _, kind := range []string{"version", "source-hash", "foreign-id", "ordinal", "generated-default", "overflow"} {
		copy := p
		copy.Units = append([]NativeUnitLifecyclePollution(nil), p.Units...)
		switch kind {
		case "version":
			copy.Version = "bad"
		case "source-hash":
			copy.UnitsSourceHash = "bad"
		case "foreign-id":
			copy.Units[0].ID = "FOREIGN"
		case "ordinal":
			copy.Units[0].SourceIndex = 1
		case "generated-default":
			copy.Units[0].DeathPollution = 7
		case "overflow":
			copy.Units[0].LaunchPollution = int(math.MaxInt32) + 1
			copy.Units[0].LaunchDeclared = true
		}
		runtime.NativeUnitLifecyclePollution = &copy
		if err := ValidateNativeUnitLifecyclePollution(runtime); err == nil {
			t.Fatal("invalidboundsource profile admitted", kind)
		}
	}
}
