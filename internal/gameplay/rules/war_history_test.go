package rules

import (
	"strings"
	"testing"
)

func TestWarHistoryRuntimeProfileExplicitClosedAndLegacyOmitted(t *testing.T) {
	runtime := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Units: []RuntimeUnitDefinition{{ID: "unit", Domain: "land", Movement: 1, Health: 1}}, Production: []RuntimeProduction{{ID: "unit", Kind: "unit", Cost: 1}}}
	raw, _, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "war_history_version") {
		t.Fatal("legacy pin acquired timing defaults")
	}
	runtime.WarHistoryVersion = OriginalWarHistoryVersion
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := CompileRuntime(raw, hash)
	if err != nil || loaded.WarHistoryVersion != OriginalWarHistoryVersion {
		t.Fatal("explicit timing rule profile not pinned", err)
	}
	runtime.WarHistoryVersion = "future"
	raw, hash, err = CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err == nil {
		t.Fatal("unsupported war timing version admitted")
	}
}
