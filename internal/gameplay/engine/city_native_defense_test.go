package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeCityDefenseState(t *testing.T) State {
	t.Helper()
	state := fixtureState()
	runtime := rules.RuntimeRules{Family: "retail", CompatibilityVersion: rules.CTP2CompatibilityVersion, Starter: rules.RuntimeStarter{Domain: DomainLand, Movement: 100, Health: 10}, Units: []rules.RuntimeUnitDefinition{{ID: "UNIT", Domain: DomainLand, Movement: 100, Health: 10}}, Production: []rules.RuntimeProduction{{ID: "UNIT", Kind: "unit"}, {ID: "WALL", Kind: "building", OriginalDefense: &rules.RuntimeBuildingDefense{Version: rules.OriginalCityDefenseVersion, SourceIndex: 1, DefendersPercent: 0.125}}, {ID: "ALT", Kind: "building", OriginalDefense: &rules.RuntimeBuildingDefense{Version: rules.OriginalCityDefenseVersion, SourceIndex: 2, DefendersPercent: 0.3333333333333333}}}, Governments: []rules.RuntimeGovernmentDefinition{{ID: "G", DefenseCoef: 1.5, OriginalDefense: &rules.RuntimeGovernmentDefense{Version: rules.OriginalCityDefenseVersion}}}}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = rulesRuntimePin(raw, hash)
	state.Nations = []Nation{{ID: "nation-a", GovernmentID: "G"}, {ID: "nation-b", GovernmentID: "G"}}
	state.Cities = []City{{ID: "own", OwnerID: "player-a", TileID: "a", Population: 1, Buildings: []Building{{ID: "WALL", ObsoletedBy: "ADV_OLD"}}}, {ID: "foreign", OwnerID: "player-b", TileID: "b", Population: 1, Buildings: []Building{{ID: "FOREIGN_PRIVATE_BUILDING"}}}}
	state.Wonders = []Wonder{{ID: "own-grant", OwnerID: "player-a", Scope: "owner", Effects: []Effect{{ID: "WALL", Kind: EffectBuildingEverywhere}, {ID: "ALT", Kind: EffectBuildingEverywhere}}}}
	return state
}
func rulesRuntimePin(raw []byte, hash string) RulesPin {
	return RulesPin{Version: rules.CTP2CompatibilityVersion, ContentHash: hash, Definitions: raw}
}

// Source effective buildings are direct OR wonder-granted, not summed twice;
// exact native optional double and current government coefficient are required.
func TestNativeCityDefenseFactUsesOwnedEffectiveBuildingsAndCurrentGovernment(t *testing.T) {
	state := nativeCityDefenseState(t)
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	bonus := inspector.CityDefenderBonus("own", "player-a")
	if bonus == nil || *bonus != 0.6875 {
		t.Fatalf("owned effective native double bonus=%v", bonus)
	}
	if inspector.CityDefenderBonus("foreign", "player-a") != nil || inspector.CityDefenderBonus("missing", "player-a") != nil {
		t.Fatal("foreign/missing city private bonus disclosed")
	}
	state.Wonders[0].Destroyed = true
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	bonus = inspector.CityDefenderBonus("own", "player-a")
	if bonus == nil || *bonus != 0.1875 {
		t.Fatal("destroyed effective building grant retained")
	}
	state.Nations[0].Advances = []string{"ADV_OLD"}
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	bonus = inspector.CityDefenderBonus("own", "player-a")
	if bonus == nil || *bonus != 0 {
		t.Fatal("obsolete own building did not produce known empty effective bonus")
	}
}
func TestNativeCityDefenseDoesNotGuessLegacyMetadataOrCurrentGovernment(t *testing.T) {
	state := nativeCityDefenseState(t)
	state.Nations[0].GovernmentID = ""
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.CityDefenderBonus("own", "player-a") != nil {
		t.Fatal("missing actual government fabricated native defense coefficient")
	}
	state = nativeCityDefenseState(t)
	runtime, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	for index := range runtime.Production {
		if runtime.Production[index].ID == "ALT" {
			runtime.Production[index].OriginalDefense = nil
		}
	}
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	state.Rules = rulesRuntimePin(raw, hash)
	inspector, err = NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	if inspector.CityDefenderBonus("own", "player-a") != nil {
		t.Fatal("missing effective building profile inferred from old gameplay values")
	}
}
