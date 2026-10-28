package retail

import "strings"

type GovernorBuildList struct{ Items []string }
type BuildSequenceElement struct {
	AllUnits, Garrison                      bool
	Buildings, Wonders                      *GovernorBuildList // nil means absent; present-empty is distinct
	Freight, Infrastructure, Capitalization bool
}
type CityBuildInput struct {
	Inventory                                  GovernorDemandInput
	Demand                                     GovernorDemand
	City                                       GovernorBuildContext
	Elements                                   []BuildSequenceElement
	Buildings, Wonders                         []BuildAvailability
	Full, CanInfrastructure, CanCapitalization bool
}
type ProductionChoice struct {
	Kind, ItemID string
	Role         UnitRole
	Fallback     bool
}

// ChooseNextBuild ports ComputeNextBuildItem's ordered branch structure. It is
// a suggestion only, never queue mutation or an authoritative legality bypass.
func ChooseNextBuild(input CityBuildInput) (ProductionChoice, error) {
	_, availability, err := prepareGovernorBuild(input.Inventory, input.Demand, input.City)
	if err != nil {
		return ProductionChoice{}, err
	}
	buildings, err := governorIndex(input.Buildings, func(f BuildAvailability) string { return f.ID })
	if err != nil {
		return ProductionChoice{}, err
	}
	wonders, err := governorIndex(input.Wonders, func(f BuildAvailability) string { return f.ID })
	if err != nil {
		return ProductionChoice{}, err
	}
	// Original data closure is a whole-program invariant, not a reason to accept a
	// broken later reference merely because an earlier element currently wins.
	for _, element := range input.Elements {
		if element.Buildings != nil {
			if err := governorReferences(element.Buildings.Items, buildings); err != nil {
				return ProductionChoice{}, err
			}
		}
		if element.Wonders != nil {
			if err := governorReferences(element.Wonders.Items, wonders); err != nil {
				return ProductionChoice{}, err
			}
		}
	}
	fromUnit := func(choice UnitBuildChoice) ProductionChoice {
		return ProductionChoice{Kind: "unit", ItemID: choice.UnitID, Role: choice.Role}
	}
	for _, element := range input.Elements {
		// These are two separate source if statements. Garrison owns the subsequent
		// else-if chain; AllUnits does not, even when both flags are present.
		if element.AllUnits && !input.Full {
			choice, err := ChooseNeededUnit(input.Inventory, input.Demand, input.City)
			if err != nil {
				return ProductionChoice{}, err
			}
			if choice.UnitID != "" {
				return fromUnit(choice), nil
			}
		}
		if element.Garrison && !input.Full {
			choice, err := ChooseGarrisonUnit(input.Inventory, input.Demand, input.City)
			if err != nil {
				return ProductionChoice{}, err
			}
			if choice.UnitID != "" {
				return fromUnit(choice), nil
			}
		} else if element.Buildings != nil {
			id, err := SelectBuildingBuild(element.Buildings.Items, input.Buildings)
			if err != nil {
				return ProductionChoice{}, err
			}
			if id != "" {
				return ProductionChoice{Kind: "building", ItemID: id, Role: UnitRoleCount}, nil
			}
		} else if element.Wonders != nil {
			id, err := SelectWonderBuild(element.Wonders.Items, input.Wonders)
			if err != nil {
				return ProductionChoice{}, err
			}
			if id != "" {
				return ProductionChoice{Kind: "wonder", ItemID: id, Role: UnitRoleCount}, nil
			}
		} else if element.Freight {
			demand := input.Demand.Roles[RoleFreight]
			if fact, ok := availability[strings.ToLower(demand.BestID)]; ok && demand.Desired > 0 && fact.Player && fact.City {
				return ProductionChoice{Kind: "unit", ItemID: fact.ID, Role: RoleFreight}, nil
			}
		} else if element.Infrastructure {
			if input.CanInfrastructure {
				return ProductionChoice{Kind: "infrastructure", Role: UnitRoleCount}, nil
			}
		} else if element.Capitalization {
			if input.CanCapitalization {
				return ProductionChoice{Kind: "capitalization", Role: UnitRoleCount}, nil
			}
		}
	}
	// Source's unconditional final m_bestType fallback may be -1, unavailable to
	// this city or blocked by a full army cell. No suggestion is safer than an
	// invalid record/command. Valid in-range defense fallback remains unchanged.
	if !input.Full {
		best := input.Demand.Roles[RoleDefense].BestID
		if best != "" {
			if fact, ok := availability[strings.ToLower(best)]; ok && fact.Player && fact.City {
				return ProductionChoice{Kind: "unit", ItemID: fact.ID, Role: RoleDefense, Fallback: true}, nil
			}
		}
	}
	return ProductionChoice{Role: UnitRoleCount}, nil
}
