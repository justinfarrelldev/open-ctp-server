package rules

import (
	"strings"
	"testing"
)

func TestDiplomaticCommandsProfileExplicitClosedAndLegacyOmitted(t *testing.T) {
	// New shared negotiation mechanics are NEVER selected by a controller kind.
	r := RuntimeRules{CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Units: []RuntimeUnitDefinition{{ID: "unit", Domain: "land", Movement: 1, Health: 1}}, Production: []RuntimeProduction{{ID: "unit", Kind: "unit", Cost: 1}}}
	raw, _, err := CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "diplomatic_commands_version") {
		t.Fatal("legacy pin acquired new diplomacy semantics")
	}
	r.DiplomaticCommandsVersion = OriginalDiplomaticCommandsVersion
	raw, hash, err := CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := CompileRuntime(raw, hash)
	if err != nil || loaded.DiplomaticCommandsVersion != OriginalDiplomaticCommandsVersion {
		t.Fatal("actual new protocol version not pinned", err)
	}
	r.DiplomaticCommandsVersion = "future"
	raw, hash, err = CanonicalRuntimeDefinitions(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileRuntime(raw, hash); err == nil {
		t.Fatal("future negotiation version admitted")
	}
}
