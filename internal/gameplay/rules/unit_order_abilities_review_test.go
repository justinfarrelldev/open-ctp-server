package rules

import (
	"os"
	"path/filepath"
	"testing"
)

// Literal independent getter-to-pretest pairs transcribed from UnitValidForOrder;
// do not derive expected mappings/priority from the implementation table.
func TestOriginalUnitOrderAbilitiesAllReleasedGetterMappings(t *testing.T) {
	pairs := [][2]string{{"CanEntrench", "CanEntrench"}, {"CanSue", "CanSue"}, {"CanSueFranchise", "CanSue"}, {"CanCreateFranchise", "CreateFranchise"}, {"CanInvestigateCity", "InvestigateCity"}, {"CanStealTechnology", "StealTechnology"}, {"CanInciteRevolution", "InciteRevolution"}, {"CanAssassinateRuler", "AssasinateRuler"}, {"CanExpel", "CanExpel"}, {"EstablishEmbassy", "EstablishEmbassy"}, {"ThrowParty", "ThrowParty"}, {"CanCauseUnhappiness", "CauseUnhappiness"}, {"CanPlantNuke", "PlantNuke"}, {"CanSlaveRaid", "SlaveRaids"}, {"CanEnslaveSettler", "SettlerSlaveRaids"}, {"CanUndergroundRailway", "UndergroundRailway"}, {"CanInciteUprising", "SlaveUprising"}, {"CanBioTerror", "BioTerror"}, {"CanPlague", "Plague"}, {"CanNanoInfect", "NanoTerror"}, {"CanConvertCity", "ConvertCities"}, {"CanReformCity", "CanReform"}, {"CanSellIndulgences", "IndulgenceSales"}, {"CanSoothsay", "CanSoothsay"}, {"CanCreatePark", "CreateParks"}, {"CanPillage", "CanPillage"}, {"CanInjoin", "CanInjoin"}, {"CanInterceptTrade", "CanPirate"}, {"CanAdvertise", "Advertise"}, {"CanNukeCity", "NuclearAttack"}, {"CanTarget", "NuclearAttack"}, {"CanTransport", "CargoData"}, {"CanLaunch", "SpaceLaunch"}}
	for _, pair := range pairs {
		t.Run(pair[0], func(t *testing.T) {
			unit := projectRetailUnit(RetailUnit{RawFields: []RetailRawField{{Key: pair[1]}}})
			order := RuntimeOrderDefinition{UnitPretest: []string{pair[0]}}
			allowed, known, err := OriginalUnitValidForOrder(order, unit)
			if err != nil || !known || !allowed {
				t.Fatalf("native %s -> %s absent: %v %v %v", pair[1], pair[0], allowed, known, err)
			}
			empty := projectRetailUnit(RetailUnit{})
			allowed, known, err = OriginalUnitValidForOrder(order, empty)
			if err != nil || !known || allowed {
				t.Fatal("absent source getter capability invented")
			}
		})
	}
	cases := []struct {
		name string
		unit RetailUnit
	}{{"CanAttack", RetailUnit{Attack: 1}}, {"CanBombard", RetailUnit{RawFields: []RetailRawField{{Key: "CanBombard", Values: []string{"Mountain"}}}}}, {"CanSettle", RetailUnit{Flags: []string{"SettleLand"}}}, {"CanSettle", RetailUnit{Flags: []string{"SettleWater"}}}, {"CanBeTransported", RetailUnit{Size: "Small"}}, {"CanBeTransported", RetailUnit{Size: "Medium"}}}
	for _, tc := range cases {
		allowed, known, err := OriginalUnitValidForOrder(RuntimeOrderDefinition{UnitPretest: []string{tc.name}}, projectRetailUnit(tc.unit))
		if err != nil || !known || !allowed {
			t.Fatalf("numeric/bitset predicate %s source missing", tc.name)
		}
	}
	unit := projectRetailUnit(RetailUnit{Flags: []string{"CanEntrench"}})
	allowed, known, err := OriginalUnitValidForOrder(RuntimeOrderDefinition{UnitPretest: []string{"CanEntrench", "CanAttack"}}, unit)
	if err != nil || !known || allowed {
		t.Fatal("input flag order/OR replaced native CanAttack-first else-if priority")
	}
	for _, bad := range [][]string{{"CanUpgrade"}, {"CanSue", "CanSue"}} {
		if _, _, err := OriginalUnitValidForOrder(RuntimeOrderDefinition{UnitPretest: bad}, unit); err == nil {
			t.Fatal("unadmitted/duplicate original order pretest accepted")
		}
	}
}
func TestOriginalUnitOrderTransportableSizeAgreesWithAcceptedNativeMobilityCase(t *testing.T) {
	unit := projectRetailUnit(RetailUnit{Size: "medium"})
	if unit.Mobility == nil || unit.Mobility.Sizes != NativeSizeMedium {
		t.Fatal("fixture did not produce admitted source size")
	}
	allowed, known, err := OriginalUnitValidForOrder(RuntimeOrderDefinition{UnitPretest: []string{"CanBeTransported"}}, unit)
	if err != nil || !known || !allowed {
		t.Fatal("native size profile accepted Medium while order capability falsely denied it based on case")
	}
}

func TestSelectedOriginalUnitOrderAbilitiesLawyerFighterAndCarrier(t *testing.T) {
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	if root == "" {
		t.Skip("selected original-schema installation is opt-in, not independently authenticated")
	}
	source, err := LoadRetailRulesFromDirectory(filepath.Join(root, "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := ProjectRetailRuntime(source)
	types := make(map[string]RuntimeUnitDefinition)
	for _, unit := range runtime.Units {
		if err := ValidateRuntimeUnitOrderAbilities(unit.OrderAbilities); err != nil || unit.OrderAbilities == nil {
			t.Fatalf("selected %s native abilities unavailable %v", unit.ID, err)
		}
		types[unit.ID] = unit
	}
	for _, tc := range []struct {
		unit, flag string
		want       bool
	}{{"UNIT_LAWYER", "CanSueFranchise", true}, {"UNIT_LAWYER", "CanSue", true}, {"UNIT_FIGHTER", "CanAttack", true}, {"UNIT_FIGHTER", "CanBeTransported", true}, {"UNIT_FIGHTER", "CanTransport", false}, {"UNIT_AIRCRAFT_CARRIER", "CanTransport", true}, {"UNIT_AIRCRAFT_CARRIER", "CanBeTransported", false}} {
		unit, found := types[tc.unit]
		if !found {
			t.Fatalf("selected source unit %s missing", tc.unit)
		}
		allowed, known, err := OriginalUnitValidForOrder(RuntimeOrderDefinition{UnitPretest: []string{tc.flag}}, unit)
		if err != nil || !known || allowed != tc.want {
			t.Fatalf("selected %s/%s=%v known%v %v", tc.unit, tc.flag, allowed, known, err)
		}
	}
}
