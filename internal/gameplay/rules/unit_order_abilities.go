package rules

import (
	"fmt"
	"strings"
)

const OriginalUnitOrderAbilitiesVersion = "ctp2-2003-unit-order-abilities-v1"

// RuntimeUnitOrderAbilities is a closed public set of native UNIT capability
// predicates. Nil old pins remain unknown; a present empty set is known false.
// None/Invalid/stale FaithHeal are order conditions, not invented unit traits.
type RuntimeUnitOrderAbilities struct {
	Version  string   `json:"version"`
	Pretests []string `json:"pretests,omitempty"`
}
type nativeUnitOrderPredicate struct{ name, field string }

// ArmyData::UnitValidForOrder priority (not order.cdb declaration order).
// AI-035 adds the missing franchise lawsuit branch using real CanSue ability.
var nativeUnitOrderPredicates = []nativeUnitOrderPredicate{
	{"CanAttack", "@attack"}, {"CanEntrench", "CanEntrench"}, {"CanSue", "CanSue"}, {"CanSueFranchise", "CanSue"}, {"CanCreateFranchise", "CreateFranchise"}, {"CanInvestigateCity", "InvestigateCity"}, {"CanBombard", "@bombard"}, {"CanSettle", "@settle"}, {"CanStealTechnology", "StealTechnology"}, {"CanInciteRevolution", "InciteRevolution"}, {"CanAssassinateRuler", "AssasinateRuler"}, {"CanExpel", "CanExpel"}, {"EstablishEmbassy", "EstablishEmbassy"}, {"ThrowParty", "ThrowParty"}, {"CanCauseUnhappiness", "CauseUnhappiness"}, {"CanPlantNuke", "PlantNuke"}, {"CanSlaveRaid", "SlaveRaids"}, {"CanEnslaveSettler", "SettlerSlaveRaids"}, {"CanUndergroundRailway", "UndergroundRailway"}, {"CanInciteUprising", "SlaveUprising"}, {"CanBioTerror", "BioTerror"}, {"CanPlague", "Plague"}, {"CanNanoInfect", "NanoTerror"}, {"CanConvertCity", "ConvertCities"}, {"CanReformCity", "CanReform"}, {"CanSellIndulgences", "IndulgenceSales"}, {"CanSoothsay", "CanSoothsay"}, {"CanCreatePark", "CreateParks"}, {"CanPillage", "CanPillage"}, {"CanInjoin", "CanInjoin"}, {"CanInterceptTrade", "CanPirate"}, {"CanAdvertise", "Advertise"}, {"CanNukeCity", "NuclearAttack"}, {"CanTransport", "CargoData"}, {"CanBeTransported", "@size"}, {"CanLaunch", "SpaceLaunch"}, {"CanTarget", "NuclearAttack"},
}

func ValidateRuntimeUnitOrderAbilities(profile *RuntimeUnitOrderAbilities) error {
	if profile == nil {
		return nil
	}
	if profile.Version != OriginalUnitOrderAbilitiesVersion || len(profile.Pretests) > len(nativeUnitOrderPredicates) {
		return fmt.Errorf("unsupported/unbounded native unit order abilities")
	}
	seen := make(map[string]bool, len(profile.Pretests))
	for _, ability := range profile.Pretests {
		known := false
		for _, predicate := range nativeUnitOrderPredicates {
			known = known || predicate.name == ability
		}
		if !known || seen[ability] {
			return fmt.Errorf("invalid/duplicate native unit order ability")
		}
		seen[ability] = true
	}
	return nil
}
func originalUnitField(unit RetailUnit, key string) bool {
	return len(unit.FieldsByKey(key)) > 0 || retailContainsString(unit.Flags, key)
}
func originalTransportableSize(unit RetailUnit) bool {
	fields := unit.FieldsByKey("Size")
	if len(fields) == 0 {
		return strings.EqualFold(unit.Size, "Small") || strings.EqualFold(unit.Size, "Medium")
	}
	for _, field := range fields {
		for _, value := range field.Values {
			if strings.EqualFold(value, "Small") || strings.EqualFold(value, "Medium") {
				return true
			}
		}
	}
	return false
}
func projectOriginalUnitOrderAbilities(unit RetailUnit) *RuntimeUnitOrderAbilities {
	result := &RuntimeUnitOrderAbilities{Version: OriginalUnitOrderAbilitiesVersion}
	for _, predicate := range nativeUnitOrderPredicates {
		capable := false
		switch predicate.field {
		case "@attack":
			capable = unit.Attack > 0
		case "@bombard":
			capable = len(retailUnitCanBombardEffects(unit.RawFields)) > 0
		case "@settle":
			capable = originalUnitField(unit, "SettleLand") || originalUnitField(unit, "SettleWater")
			for _, field := range unit.FieldsByKey("Settle") {
				for _, bit := range field.Values {
					switch strings.ToLower(bit) {
					case "land", "water":
						capable = true
					case "mountain", "space":
					default:
						return nil
					}
				}
			}
		case "@size":
			capable = originalTransportableSize(unit)
		default:
			capable = originalUnitField(unit, predicate.field)
		}
		if capable {
			result.Pretests = append(result.Pretests, predicate.name)
		}
	}
	return result
}

// OriginalUnitValidForOrder is a source ordered else-if capability test, NOT a
// target/readiness/gold check or ordinary command permission. AI-035 uses actual
// CanSue for CanSueFranchise; no unsupported FaithHeal ability is fabricated.
func OriginalUnitValidForOrder(order RuntimeOrderDefinition, unit RuntimeUnitDefinition) (bool, bool, error) {
	if err := ValidateRuntimeUnitOrderAbilities(unit.OrderAbilities); err != nil {
		return false, false, err
	}
	schema, _, err := originalOrderSchema()
	if err != nil {
		return false, false, err
	}
	if len(order.UnitPretest) > len(schema.Fields) {
		return false, false, fmt.Errorf("unbounded unit order pretests")
	}
	flags := make(map[string]bool, len(order.UnitPretest))
	for _, flag := range order.UnitPretest {
		field, known := findAIField(schema.Fields, "UnitPretest_"+flag)
		if !known || field.Name != "UnitPretest_"+flag || field.Type != "flag" || flags[flag] {
			return false, false, fmt.Errorf("invalid/duplicate original unit order pretest")
		}
		flags[flag] = true
	}
	for _, predicate := range nativeUnitOrderPredicates {
		if flags[predicate.name] {
			if unit.OrderAbilities == nil {
				return false, false, nil
			}
			return retailContainsString(unit.OrderAbilities.Pretests, predicate.name), true, nil
		}
	}
	return flags["None"], true, nil
}
