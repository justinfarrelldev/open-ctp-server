package retail

import (
	"fmt"
	"strings"
)

type GovernorBuildContext struct {
	Robot, AdjacentOcean                             bool
	TransportProductionLevel, SettlerProductionLevel float64
	Availability                                     []BuildAvailability
	GarrisonComplete, GarrisonOtherCities            bool
	GarrisonUnitTypeIDs                              []string
}
type UnitBuildChoice struct {
	UnitID string
	Role   UnitRole
}

func prepareGovernorBuild(input GovernorDemandInput, demand GovernorDemand, city GovernorBuildContext) (map[string]GovernorUnit, map[string]BuildAvailability, error) {
	units, err := governorIndex(input.Units, func(u GovernorUnit) string { return u.ID })
	if err != nil {
		return nil, nil, err
	}
	availability, err := governorIndex(city.Availability, func(f BuildAvailability) string { return f.ID })
	if err != nil {
		return nil, nil, err
	}
	if !finite(city.TransportProductionLevel, city.SettlerProductionLevel) {
		return nil, nil, fmt.Errorf("invalid unit production threshold")
	}
	for role, policy := range input.Policy.Roles {
		if err := governorReferences(policy.Units, units); err != nil {
			return nil, nil, err
		}
		if id := demand.Roles[role].BestID; id != "" {
			if _, ok := units[strings.ToLower(id)]; !ok {
				return nil, nil, fmt.Errorf("unknown best unit demand")
			}
		}
	}
	if err := governorReferences(city.GarrisonUnitTypeIDs, units); err != nil {
		return nil, nil, err
	}
	return units, availability, nil
}
func governorRatioAbove(current, maximum int64, threshold float64) bool {
	if maximum == 0 {
		return current > 0
	} // +Inf > finite; 0/0 and -Inf never pass
	return float64(current)/float64(maximum) > threshold
}
func finishGovernorUnitChoice(input GovernorDemandInput, demand GovernorDemand, availability map[string]BuildAvailability, city GovernorBuildContext, role UnitRole) (UnitBuildChoice, error) {
	if role == UnitRoleCount {
		return UnitBuildChoice{Role: UnitRoleCount}, nil
	}
	best := demand.Roles[role].BestID
	if fact, ok := availability[strings.ToLower(best)]; ok && fact.Player && fact.City {
		return UnitBuildChoice{UnitID: fact.ID, Role: role}, nil
	}
	// City restrictions trigger fallback only within the chosen category, not a
	// new comparison against other roles' production deficits.
	unit, err := SelectUnitBuild(input.Policy.Roles[role].Units, city.Availability, true)
	return UnitBuildChoice{UnitID: unit, Role: role}, err
}
func ChooseNeededUnit(input GovernorDemandInput, demand GovernorDemand, city GovernorBuildContext) (UnitBuildChoice, error) {
	units, availability, err := prepareGovernorBuild(input, demand, city)
	if err != nil {
		return UnitBuildChoice{}, err
	}
	selected := UnitRoleCount
	maximum := int64(0)
	for role := UnitRole(0); role < UnitRoleCount; role++ {
		if !city.Robot && (role == RoleSettler || role == RoleSpecial || role == RoleSeaTransport || role == RoleAirTransport) {
			continue
		}
		if !city.AdjacentOcean && (role == RoleSeaTransport || role == RoleSea) {
			continue
		}
		if role == RoleFreight {
			continue
		}
		item := demand.Roles[role]
		if item.BestID == "" {
			continue
		}
		count := item.Desired
		if role == RoleSettler {
			count = item.Maximum
		}
		production, err := checkedGovernorMultiply(units[strings.ToLower(item.BestID)].ShieldCost, count)
		if err != nil {
			return UnitBuildChoice{}, err
		}
		if production <= 0 {
			continue
		}
		if role == RoleSeaTransport || role == RoleAirTransport {
			if governorRatioAbove(demand.CurrentShieldCost, demand.MaximumShieldCost, city.TransportProductionLevel) {
				selected = role
				break
			}
		} else if role == RoleSettler {
			if governorRatioAbove(demand.CurrentShieldCost, demand.MaximumShieldCost, city.SettlerProductionLevel) {
				selected = role
				break
			}
		} else if production > maximum {
			selected = role
			maximum = production
		}
	}
	return finishGovernorUnitChoice(input, demand, availability, city, selected)
}
func ChooseGarrisonUnit(input GovernorDemandInput, demand GovernorDemand, city GovernorBuildContext) (UnitBuildChoice, error) {
	units, availability, err := prepareGovernorBuild(input, demand, city)
	if err != nil {
		return UnitBuildChoice{}, err
	}
	if city.GarrisonComplete && !city.GarrisonOtherCities {
		return UnitBuildChoice{Role: UnitRoleCount}, nil
	}
	maximum := int64(0)
	selected := UnitRoleCount
	for role := RoleRanged; role < UnitRoleCount; role++ {
		item := demand.Roles[role]
		if item.BestID == "" {
			continue
		}
		count := item.GarrisonMissing
		if !city.GarrisonComplete {
			count = item.PerCityGarrison
			for _, id := range city.GarrisonUnitTypeIDs {
				if strings.EqualFold(id, item.BestID) {
					count, err = checkedGovernorSubtract(count, 1)
					if err != nil {
						return UnitBuildChoice{}, err
					}
				}
			}
		}
		production, err := checkedGovernorMultiply(count, units[strings.ToLower(item.BestID)].ShieldCost)
		if err != nil {
			return UnitBuildChoice{}, err
		}
		if production > maximum {
			maximum = production
			selected = role
		}
	}
	return finishGovernorUnitChoice(input, demand, availability, city, selected)
}

type CityCriteria uint16

const (
	CityProduction CityCriteria = 1 << iota
	CityGrowth
	CityCommerce
	CityHappiness
	CityThreat
	CityPower
	CityDefault
)
const allCityCriteria = CityProduction | CityGrowth | CityCommerce | CityHappiness | CityThreat | CityPower | CityDefault

type CityRanks struct{ Production, Growth, Commerce, Happiness, Threat, Power float64 }
type BuildSequenceRule struct {
	SequenceID  string
	Priority    int32
	Criteria    CityCriteria
	Top, Bottom *float64
}

func validateCityRanks(ranks CityRanks) error {
	for _, rank := range []float64{ranks.Production, ranks.Growth, ranks.Commerce, ranks.Happiness, ranks.Threat, ranks.Power} {
		if !finite(rank) || rank < 0 || rank > 1 {
			return fmt.Errorf("invalid own-city rank")
		}
	}
	return nil
}

func SelectBuildSequence(rules []BuildSequenceRule, ranks CityRanks) (string, error) {
	if err := validateCityRanks(ranks); err != nil {
		return "", err
	}
	selected := -1
	priority := int32(-99999)
	for i, rule := range rules {
		if strings.TrimSpace(rule.SequenceID) == "" || rule.Criteria == 0 || rule.Criteria&^allCityCriteria != 0 || rule.Top != nil && !finite(*rule.Top) || rule.Bottom != nil && !finite(*rule.Bottom) {
			return "", fmt.Errorf("invalid build-sequence rule")
		}
		if selected >= 0 && rule.Priority < priority {
			continue
		}
		rank := 0.0
		switch {
		case rule.Criteria&CityProduction != 0:
			rank = ranks.Production
		case rule.Criteria&CityGrowth != 0:
			rank = ranks.Growth
		case rule.Criteria&CityCommerce != 0:
			rank = ranks.Commerce
		case rule.Criteria&CityHappiness != 0:
			rank = ranks.Happiness
		case rule.Criteria&CityThreat != 0:
			rank = ranks.Threat
		case rule.Criteria&CityPower != 0:
			rank = ranks.Power
		case rule.Criteria&CityDefault != 0:
			if selected < 0 {
				selected = i
				priority = rule.Priority
			}
			continue // never consume an unrelated stale/uninitialized rank for DEFAULT
		}
		if rule.Top != nil && rank >= 1-*rule.Top || rule.Bottom != nil && rank <= *rule.Bottom {
			selected = i
			priority = rule.Priority
		}
	}
	if selected < 0 {
		if len(rules) == 0 {
			return "", nil
		}
		selected = len(rules) - 1
	}
	return rules[selected].SequenceID, nil
}
