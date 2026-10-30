package rules

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Player::CanBuildUnit uses raw DB bits, including value-bearing structures,
// rather than a movement role or an absent legacy gameplay effect.
func TestOriginalUnitBuildabilityProjectsSourceBitsAndExplicitClosure(t *testing.T) {
	source := RetailUnit{ID: "source", Flags: []string{"CantBuild", "NoSlaves"}, RawFields: []RetailRawField{{Key: "NuclearAttack", Fields: []RetailRawField{{Key: "Sound", Values: []string{"S"}}}}, {Key: "SlaveRaids", Fields: []RetailRawField{{Key: "Effect", Values: []string{"E"}}}}, {Key: "SettlerSlaveRaids"}, {Key: "SlaveUprising"}, {Key: "CreateParks"}}}
	profile := projectRetailUnit(source).Buildability
	if profile == nil || !profile.CantBuild || !profile.NoSlaves || !profile.NuclearAttack || !profile.SlaveRaids || !profile.SettlerSlaveRaids || !profile.SlaveUprising || !profile.CreateParks || profile.Excluded {
		t.Fatalf("raw source build flags lost: %+v", profile)
	}
}
func TestOriginalUnitBuildabilityClosedFlagsCannotDefaultMissingNativeFacts(t *testing.T) {
	raw, err := json.Marshal(RuntimeUnitBuildability{})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"missing", "null", "unknown", "duplicate", "wrong-type"} {
		t.Run(kind, func(t *testing.T) {
			text := string(raw)
			switch kind {
			case "missing":
				text = strings.Replace(text, `"excluded":false,`, "", 1)
			case "null":
				text = strings.Replace(text, `"excluded":false`, `"excluded":null`, 1)
			case "unknown":
				text = strings.Replace(text, `"excluded":false`, `"future":true`, 1)
			case "duplicate":
				text = strings.Replace(text, `"excluded":false`, `"excluded":true,"excluded":false`, 1)
			case "wrong-type":
				text = strings.Replace(text, `"excluded":false`, `"excluded":0`, 1)
			}
			var flags RuntimeUnitBuildability
			if err := json.Unmarshal([]byte(text), &flags); err == nil {
				t.Fatal("missing/ambiguous native flags were guessed false or ignored")
			}
		})
	}
	var flags RuntimeUnitBuildability
	if err := json.Unmarshal(raw, &flags); err != nil {
		t.Fatal("explicit false flags rejected", err)
	}
}

func TestOriginalUnitBuildabilityCacheReadsOwnAllProfilePointers(t *testing.T) {
	runtime := settlementRuntimeFixture()
	runtime.UnitBuildPolicyVersion = OriginalUnitBuildPolicyVersion
	for n := range runtime.Units {
		runtime.Units[n].Buildability = &RuntimeUnitBuildability{CantBuild: true}
	}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	first, err := CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	first.Units[0].Buildability.CantBuild = false
	second, err := CompileRuntime(raw, hash)
	if err != nil || !second.Units[0].Buildability.CantBuild {
		t.Fatal("caller mutation changed immutable build flags/cache", err)
	}
}

func TestOriginalUnitBuildabilityLegacyOmissionAndProfileAdmission(t *testing.T) {
	runtime := RuntimeRules{Production: []RuntimeProduction{{ID: "u", Kind: "unit", Cost: 1}}, CompatibilityVersion: CTP2CompatibilityVersion, Starter: RuntimeStarter{Domain: "land", Movement: 1, Health: 1}, Units: []RuntimeUnitDefinition{{ID: "u", Domain: "land", Movement: 1, Health: 1}}}
	raw, hash, err := CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("buildability")) || bytes.Contains(raw, []byte("unit_build_policy_version")) {
		t.Fatal("old pin silently acquired native build gates")
	}
	if _, err = CompileRuntime(raw, hash); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"unknown", "missing-unit", "unbound"} {
		t.Run(kind, func(t *testing.T) {
			copy := runtime
			copy.Units = append([]RuntimeUnitDefinition(nil), runtime.Units...)
			copy.UnitBuildPolicyVersion = OriginalUnitBuildPolicyVersion
			switch kind {
			case "unknown":
				copy.UnitBuildPolicyVersion = "future"
			case "missing-unit":
			case "unbound":
				copy.UnitBuildPolicyVersion = ""
				copy.Units[0].Buildability = &RuntimeUnitBuildability{}
			}
			raw, hash, err := CanonicalRuntimeDefinitions(copy)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = CompileRuntime(raw, hash); err == nil {
				t.Fatal("unsupported/incomplete/unbound player build profile admitted")
			}
		})
	}
	runtime.UnitBuildPolicyVersion = OriginalUnitBuildPolicyVersion
	runtime.Units[0].Buildability = &RuntimeUnitBuildability{CantBuild: true}
	raw, hash, err = CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	compiled, err := CompileRuntime(raw, hash)
	if err != nil || compiled.UnitBuildPolicyVersion != OriginalUnitBuildPolicyVersion || !compiled.Units[0].Buildability.CantBuild {
		t.Fatal("explicit source closure lost", err)
	}
}
