package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// MilitaryReadiness::GetSupportCost uses raw doubles and generated source0.
func TestNativeReadinessMaterialImportsOneRawSourceClosure(t *testing.T) {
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
	profile, err := ImportNativeReadinessMaterial(dir, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Version != NativeReadinessMaterialVersion || len(profile.Units) != len(runtime.Units) || len(profile.Governments) != len(runtime.Governments) {
		t.Fatal("incomplete actual source closure", profile)
	}
	unit, known := profile.Unit("UNIT_WARRIOR")
	if !known || unit.ShieldHunger != 1 || unit.NeedsNoSupport {
		t.Fatal("source warrior hunger1", unit)
	}
	raw, _ := json.Marshal(profile)
	for _, bad := range []string{"null", strings.Replace(string(raw), `"units":`, `"units":null,"units":`, 1), strings.Replace(string(raw), `"shield_hunger":1`, `"shield_hunger":null`, 1)} {
		var got RuntimeNativeReadinessMaterial
		if json.Unmarshal([]byte(bad), &got) == nil {
			t.Fatal("unclosed material source profile", bad)
		}
	}
}

func TestNativeReadinessMaterialCannotActivateWithoutCanonicalHealthArmyAndSourcePipeline(t *testing.T) {
	runtime := nativeEconomyStateForMaterialAdmission(t)
	runtime.NativeReadiness = &RuntimeNativeReadiness{Version: NativeReadinessVersion, GovernmentSourceHash: strings.Repeat("a", 64), Material: &RuntimeNativeReadinessMaterial{Version: NativeReadinessMaterialVersion, UnitSourceHash: strings.Repeat("a", 64), GovernmentSourceHash: strings.Repeat("a", 64), Units: []NativeReadinessMaterialUnit{{ID: "U", SourceIndex: 0}}, Governments: []NativeReadinessMaterialGovernment{{ID: "G", SourceIndex: 0}}}, Governments: []NativeReadinessGovernment{{ID: "G", SourceIndex: 0}}}
	if err := ValidateNativeReadiness(runtime); err == nil {
		t.Fatal("material profile activated without actual health/army/queue/pipeline dependencies")
	}
}
func nativeEconomyStateForMaterialAdmission(t *testing.T) RuntimeRules {
	t.Helper()
	return RuntimeRules{Units: []RuntimeUnitDefinition{{ID: "U"}}, Governments: []RuntimeGovernmentDefinition{{ID: "G"}}}
}
