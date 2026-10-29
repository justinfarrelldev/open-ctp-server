package visibility

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeCityDefenseProjectsOnlyCurrentOwnedExactFactAndPreservesLegacyOmission(t *testing.T) {
	state := fixtureState()
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: engine.DomainLand, Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "UNIT", Domain: engine.DomainLand, Movement: 100, Health: 10}}, Production: []rules.RuntimeProduction{{ID: "UNIT", Kind: "unit"}, {ID: "WALL", Kind: "building", OriginalDefense: &rules.RuntimeBuildingDefense{Version: rules.OriginalCityDefenseVersion, SourceIndex: 1, DefendersPercent: 0.125}}}, Governments: []rules.RuntimeGovernmentDefinition{{ID: "G", DefenseCoef: 2, OriginalDefense: &rules.RuntimeGovernmentDefense{Version: rules.OriginalCityDefenseVersion}}}}
	pin := func() {
		raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
		if err != nil {
			t.Fatal(err)
		}
		state.Rules = engine.RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}
	}
	pin()
	state.Nations = []engine.Nation{{ID: "a", GovernmentID: "G"}, {ID: "b", GovernmentID: "G"}}
	state.Cities = []engine.City{{ID: "own", OwnerID: "a", TileID: "0,0", Population: 1, Buildings: []engine.Building{{ID: "WALL"}}}, {ID: "visible-foreign", OwnerID: "b", TileID: "1,0", Population: 1, Buildings: []engine.Building{{ID: "PRIVATE_FOREIGN_BUILDING"}}}}
	before, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	seenForeign := false
	for _, city := range before.Cities {
		if city.ID == "own" {
			if city.DefenderBonus == nil || *city.DefenderBonus != 0.25 {
				t.Fatal("exact fractional owned city bonus omitted/rounded")
			}
		} else if city.ID == "visible-foreign" {
			seenForeign = true
			if city.DefenderBonus != nil {
				t.Fatal("visible foreign private government/building bonus exposed")
			}
		}
	}
	if !seenForeign {
		t.Fatal("privacy fixture did not expose the public foreign city")
	}
	state.Cities[1].Buildings = []engine.Building{{ID: "OTHER_PRIVATE_BUILDING"}}
	state.Nations[1].Gold = 9999
	after, err := Project(state, "a")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("foreign private building/government economy changed owned bonus/viewer state")
	}
	runtime.Governments[0].DefenseCoef = 0
	pin()
	zero, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, city := range zero.Cities {
		if city.ID == "own" && (city.DefenderBonus == nil || *city.DefenderBonus != 0) {
			t.Fatal("known native zero bonus omitted as legacy")
		}
	}
	runtime.Governments[0].OriginalDefense = nil
	pin()
	legacy, err := Project(state, "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(legacy)
	if err != nil || bytes.Contains(raw, []byte(`"defender_bonus"`)) {
		t.Fatal("missing native pin became a fabricated zero/new legacy field")
	}
}
