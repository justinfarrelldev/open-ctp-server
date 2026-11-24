package ai

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/governorpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func governorBuildProgram(t *testing.T, missing bool, omitSequenceRules ...bool) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["UnitBuildLists.txt"] = []byte(`L { Unit U0 Unit U1 } EMPTY {}`)
	files["BuildingBuildLists.txt"] = []byte(`BUILDINGS { Building B0 Building B1 }`)
	files["WonderBuildLists.txt"] = []byte(`WONDERS { Wonder W0 }`)
	files["BuildListSequences.txt"] = []byte(`S0 { BuildListElement { AllUnitBuildList GarrisonUnitBuildList BuildingBuildList BUILDINGS } BuildListElement { WonderBuildList WONDERS } BuildListElement { Freight } BuildListElement { Infrastructure Capitalization } } S1 { BuildListElement { BuildingBuildList BUILDINGS } }`)
	if len(omitSequenceRules) > 1 && omitSequenceRules[1] {
		files["BuildListSequences.txt"] = []byte(strings.ReplaceAll(string(files["BuildListSequences.txt"]), "S1 { BuildListElement { BuildingBuildList BUILDINGS } }", "S1 {}"))
	}
	strategy := `BASE { UnitSupportPercent 0.25 AirUnitsPercent 0.1 SeaUnitsPercent 0.2 RangedUnitsPercent 0.3 OffensiveUnitsPercent 0.15 DefensiveUnitsPercent 0.25 SettlerUnitsCount 2 SpecialUnitsCount 3 SeaTransportUnitsCount 4 AirTransportUnitsCount 5 OffensiveGarrisonCount 1 DefensiveGarrisonCount 2 RangedGarrisonCount 3 BuildTransportProductionLevel 0.4 BuildSettlerProductionLevel 0.6 AirUnitList L SeaUnitList L FreightUnitList EMPTY SpecialUnitList L SeaTransportUnitList L AirTransportUnitList L SettlerUnitList L RangedUnitList L OffensiveUnitList L DefensiveUnitList L BuildListSequenceElement { Priority 2 BuildListSequence S0 Default } BuildListSequenceElement { Priority 8 BuildListSequence S1 ProductionCities Top 0.25 } } OVERLAY { AirUnitsPercent 0.9 DefensiveGarrisonCount 7 } SIGNED { SpecialUnitsCount -2 } ABSENT {}`
	if len(omitSequenceRules) > 0 && omitSequenceRules[0] {
		strategy = strings.ReplaceAll(strategy, "BuildListSequenceElement { Priority 2 BuildListSequence S0 Default }", "")
		strategy = strings.ReplaceAll(strategy, "BuildListSequenceElement { Priority 8 BuildListSequence S1 ProductionCities Top 0.25 }", "")
	}
	if missing {
		strategy = strings.Replace(strategy, "DefensiveUnitList L", "", 1)
	}
	files["strategies.txt"] = []byte(strategy)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Unit", IDs: []string{"U0", "U1"}}, {Kind: "Building", IDs: []string{"B0", "B1"}}, {Kind: "Wonder", IDs: []string{"W0"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

// Governor::GetBuildListRecord, ComputeDesiredUnits, ComputeNextBuildItem and
// GetMatchingSequence use source role order, optional presence and list order.
func TestOriginalGovernorBuildCompilerAvailableToSharedNativeEngine(t *testing.T) {
	program := governorBuildProgram(t, false)
	active, err := program.Strategy("base", []string{"overlay"})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := governorpolicy.CompileOriginalGovernorBuildPolicy(context.Background(), program, active)
	if err != nil {
		t.Fatal(err)
	}
	if policy.CatalogHash() != program.ContentHash() || policy.DemandPolicy().Roles[retail.RoleDefense].GarrisonPerCity != 7 {
		t.Fatal("shared source compiler changed policy")
	}
}

func TestOriginalGovernorBuildBindingPreservesRolesListsFlagsThresholdsAndOverlays(t *testing.T) {
	ctx := context.Background()
	program := governorBuildProgram(t, false)
	active, err := program.Strategy("base", []string{"overlay"})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileOriginalGovernorBuildPolicy(ctx, program, active)
	if err != nil {
		t.Fatal(err)
	}
	if policy.CatalogHash() != program.ContentHash() {
		t.Fatal("governor program pin lost")
	}
	demand := policy.DemandPolicy()
	if demand.UnitSupportPercent != .25 || demand.Roles[retail.RoleAir].SupportPercent != .9 || demand.Roles[retail.RoleDefense].GarrisonPerCity != 7 || demand.Roles[retail.RoleRanged].GarrisonPerCity != 3 || demand.Roles[retail.RoleSettler].DesiredCount != 2 || demand.Roles[retail.RoleSeaTransport].DesiredCount != 4 || demand.Roles[retail.RoleAirTransport].DesiredCount != 5 || len(demand.Roles[retail.RoleFreight].Units) != 0 {
		t.Fatalf("native role/default/overlay projection changed %+v", demand)
	}
	for _, role := range []retail.UnitRole{retail.RoleAir, retail.RoleSea, retail.RoleSpecial, retail.RoleSeaTransport, retail.RoleAirTransport, retail.RoleSettler, retail.RoleRanged, retail.RoleOffense, retail.RoleDefense} {
		if strings.Join(demand.Roles[role].Units, ",") != "U0,U1" {
			t.Fatal("native unit-list ordinal/order changed")
		}
	}
	transport, settler := policy.ProductionLevels()
	if transport != .4 || settler != .6 {
		t.Fatal("active mixed-role thresholds changed")
	}
	sequence, known := policy.Sequence("s0")
	if !known || sequence.Ordinal != 0 || len(sequence.Elements) != 4 || !sequence.Elements[0].AllUnits || !sequence.Elements[0].Garrison || strings.Join(sequence.Elements[0].Buildings.Items, ",") != "B0,B1" || sequence.Elements[1].Wonders.Items[0] != "W0" || !sequence.Elements[3].Infrastructure || !sequence.Elements[3].Capitalization {
		t.Fatal("compound source element flags/list presence or record order changed")
	}
	selected, err := policy.SelectSequence(retail.CityRanks{Production: .8})
	if err != nil || selected.ID != "S1" {
		t.Fatal("source top-city priority rule lost", err)
	}
	selected, err = policy.SelectSequence(retail.CityRanks{Production: .5})
	if err != nil || selected.ID != "S0" {
		t.Fatal("native default sequence lost", err)
	}
	demand.Roles[0].Units[0] = "changed"
	sequence.Elements[0].Buildings.Items[0] = "changed"
	again, _ := policy.Sequence("S0")
	if policy.DemandPolicy().Roles[0].Units[0] != "U0" || again.Elements[0].Buildings.Items[0] != "B0" {
		t.Fatal("governor policy exposes mutable pinned lists")
	}
}
func TestSelectedInstallationGovernorBuildPolicyLiteralClosure(t *testing.T) {
	p := selectedOriginalPolicyProgram(t)
	strategy, err := p.Strategy("STRATEGY_DEFAULT", nil)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileOriginalGovernorBuildPolicy(context.Background(), p, strategy)
	if err != nil {
		t.Fatal(err)
	}
	demand := policy.DemandPolicy()
	transport, settler := policy.ProductionLevels()
	if demand.UnitSupportPercent != .15 || demand.Roles[retail.RoleDefense].SupportPercent != .4 || demand.Roles[retail.RoleDefense].GarrisonPerCity != 1 || transport != .25 || settler != .25 || strings.Join(demand.Roles[retail.RoleDefense].Units, ",") != "UNIT_WARRIOR,UNIT_HOPLITE,UNIT_PIKEMEN,UNIT_INFANTRYMAN,UNIT_FASCIST,UNIT_MARINE,UNIT_FUSION_TANK,UNIT_LEVIATHON" {
		t.Fatal("selected original default governor literal values/order changed")
	}
	sequence, err := policy.SelectSequence(retail.CityRanks{Production: .5, Growth: .5, Commerce: .5, Happiness: .5, Threat: .5, Power: .5})
	if err != nil || sequence.ID != "BUILD_LIST_SEQUENCE_DEFAULT" || sequence.Ordinal != 8 || len(sequence.Elements) != 25 || !sequence.Elements[1].Garrison || !sequence.Elements[4].AllUnits || !sequence.Elements[6].Freight || !sequence.Elements[24].Capitalization {
		t.Fatalf("selected original sequence ordinal/branch chronology changed %+v/%v", sequence, err)
	}
}
func TestOriginalGovernorPreservesSignedInRangeNativeDesiredCount(t *testing.T) {
	p := governorBuildProgram(t, false)
	active, err := p.Strategy("BASE", []string{"SIGNED"})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileOriginalGovernorBuildPolicy(context.Background(), p, active)
	if err != nil || policy.DemandPolicy().Roles[retail.RoleSpecial].DesiredCount != -2 {
		t.Fatal("signed native count became invalid/zero before source demand arithmetic", err)
	}
}
func TestOriginalGovernorBindingRejectsForeignActiveStrategyProgram(t *testing.T) {
	p := governorBuildProgram(t, false)
	foreign := governorBuildProgram(t, false, true)
	active, err := foreign.Strategy("BASE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileOriginalGovernorBuildPolicy(context.Background(), p, active); err == nil {
		t.Fatal("foreign effective strategy borrowed this program's governor pin")
	}
}
func TestOriginalGovernorEmptySequenceRulesDoNotBorrowRecordZero(t *testing.T) {
	p := governorBuildProgram(t, false, true)
	strategy, _ := p.Strategy("BASE", nil)
	policy, err := CompileOriginalGovernorBuildPolicy(context.Background(), p, strategy)
	if err != nil {
		t.Fatal(err)
	}
	choice, err := policy.SelectSequence(retail.CityRanks{})
	if err != nil || choice.ID != "" || len(choice.Elements) != 0 {
		t.Fatal("AI-012 empty rule program borrowed arbitrary sequence record0")
	}
}
func TestOriginalGovernorBuildBindingRejectsUnavailableRequiredPolicyAndCancellation(t *testing.T) {
	ctx := context.Background()
	for _, missing := range []bool{false, true} {
		p := governorBuildProgram(t, missing)
		id := "BASE"
		if !missing {
			id = "ABSENT"
		}
		active, err := p.Strategy(id, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CompileOriginalGovernorBuildPolicy(ctx, p, active); err == nil {
			t.Fatal("missing source build-list/getter became record0/default/zero")
		}
	}
	p := governorBuildProgram(t, false)
	active, _ := p.Strategy("BASE", nil)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := CompileOriginalGovernorBuildPolicy(cancelled, p, active); err == nil {
		t.Fatal("canceled governor binding accepted")
	}
}
