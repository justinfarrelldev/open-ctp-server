package retail

import (
	"fmt"
	"math"
	"strings"
)

// UnitRole is the original BUILD_UNIT_LIST ordinal, not presentation order.
type UnitRole int

const (
	RoleAir UnitRole = iota
	RoleSea
	RoleFreight
	RoleSpecial
	RoleSeaTransport
	RoleAirTransport
	RoleSettler
	RoleRanged
	RoleOffense
	RoleDefense
	UnitRoleCount
)

type GovernorUnit struct {
	ID                       string
	PlayerCanBuild           bool
	ShieldCost, ShieldHunger int64
	FreightPerUnit           float64
}
type GovernorOwnedUnit struct{ ID, TypeID string }

// QueueUnitID names only a UNIT queue head; nonunit/empty heads use empty ID.
// Garrison types are units actually observed at this own city's cell, not a
// foreign census. Ownership/visibility must be enforced by the fact producer.
type GovernorCity struct {
	ID, QueueUnitID     string
	GarrisonUnitTypeIDs []string
}
type UnitRolePolicy struct {
	Units                         []string
	SupportPercent                float64
	DesiredCount, GarrisonPerCity int64
}
type GovernorDemandPolicy struct {
	UnitSupportPercent float64
	Roles              [UnitRoleCount]UnitRolePolicy
}
type GovernorDemandInput struct {
	TotalProduction, CityLimit, NeededTransport int64
	NeededFreight                               float64
	Units                                       []GovernorUnit
	Owned                                       []GovernorOwnedUnit
	Cities                                      []GovernorCity
	Policy                                      GovernorDemandPolicy
}
type UnitRoleDemand struct {
	BestID                                             string
	Maximum, Desired, PerCityGarrison, GarrisonMissing int64
}
type GovernorDemand struct {
	Roles                                [UnitRoleCount]UnitRoleDemand
	CurrentCounts                        map[string]int64
	GarrisonComplete                     map[string]bool
	MaximumShieldCost, CurrentShieldCost int64
}

func checkedGovernorMultiply(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	if a == math.MinInt64 && b == -1 || b == math.MinInt64 && a == -1 {
		return 0, fmt.Errorf("governor multiplication overflow")
	}
	product := a * b
	if product/b != a {
		return 0, fmt.Errorf("governor multiplication overflow")
	}
	return product, nil
}
func conventionalRole(role UnitRole) bool {
	return role == RoleAir || role == RoleSea || role == RoleRanged || role == RoleOffense || role == RoleDefense
}

// ComputeUnitDemand ports Governor::ComputeDesiredUnits arithmetic and roster
// bookkeeping only. It never changes production, creates units or reads a world.
// Signed in-range source demand remains signed; invalid references/numeric
// conversions are errors rather than wrapped counts or negative DB indexing.
func ComputeUnitDemand(input GovernorDemandInput) (GovernorDemand, error) {
	result := GovernorDemand{CurrentCounts: make(map[string]int64), GarrisonComplete: make(map[string]bool)}
	units, err := governorIndex(input.Units, func(u GovernorUnit) string { return u.ID })
	if err != nil {
		return GovernorDemand{}, err
	}
	if !finite(input.Policy.UnitSupportPercent, input.NeededFreight) {
		return GovernorDemand{}, fmt.Errorf("nonfinite governor support/freight")
	}
	for _, unit := range input.Units {
		if !finite(unit.FreightPerUnit) {
			return GovernorDemand{}, fmt.Errorf("nonfinite unit freight capacity")
		}
		result.CurrentCounts[unit.ID] = 0
	}
	for _, policy := range input.Policy.Roles {
		if !finite(policy.SupportPercent) {
			return GovernorDemand{}, fmt.Errorf("nonfinite governor role support")
		}
		if err := governorReferences(policy.Units, units); err != nil {
			return GovernorDemand{}, err
		}
	}
	increment := func(id string) error {
		unit, ok := units[strings.ToLower(id)]
		if !ok {
			return fmt.Errorf("unknown governor inventory unit %q", id)
		}
		count, err := checkedGovernorAdd(result.CurrentCounts[unit.ID], 1)
		if err != nil {
			return err
		}
		result.CurrentCounts[unit.ID] = count
		return nil
	}
	owned := make(map[string]bool)
	for _, unit := range input.Owned {
		if strings.TrimSpace(unit.ID) == "" || owned[unit.ID] {
			return GovernorDemand{}, fmt.Errorf("missing/duplicate owned unit")
		}
		owned[unit.ID] = true
		if err := increment(unit.TypeID); err != nil {
			return GovernorDemand{}, err
		}
	}
	cities := make(map[string]bool)
	for _, city := range input.Cities {
		if strings.TrimSpace(city.ID) == "" || cities[city.ID] {
			return GovernorDemand{}, fmt.Errorf("missing/duplicate governor city")
		}
		cities[city.ID] = true
		if city.QueueUnitID != "" {
			if err := increment(city.QueueUnitID); err != nil {
				return GovernorDemand{}, err
			}
		}
		if err := governorReferences(city.GarrisonUnitTypeIDs, units); err != nil {
			return GovernorDemand{}, err
		}
	}
	pool, err := checkedGovernorInteger(float64(input.TotalProduction) * input.Policy.UnitSupportPercent)
	if err != nil {
		return GovernorDemand{}, err
	}
	neededCities, err := checkedGovernorSubtract(input.CityLimit, int64(len(input.Cities)))
	if err != nil {
		return GovernorDemand{}, err
	}
	unallocated := int64(0)
	for role := UnitRole(0); role < UnitRoleCount; role++ {
		policy := input.Policy.Roles[role]
		demand := &result.Roles[role]
		for i := len(policy.Units) - 1; i >= 0; i-- {
			unit := units[strings.ToLower(policy.Units[i])]
			if unit.PlayerCanBuild {
				demand.BestID = unit.ID
				break
			}
		}
		if role == RoleRanged || role == RoleOffense || role == RoleDefense {
			demand.PerCityGarrison = policy.GarrisonPerCity
		}
		if conventionalRole(role) {
			support, err := checkedGovernorInteger(float64(pool) * policy.SupportPercent)
			if err != nil {
				return GovernorDemand{}, err
			}
			if demand.BestID == "" {
				unallocated, err = checkedGovernorAdd(unallocated, support)
				if err != nil {
					return GovernorDemand{}, err
				}
				continue
			}
			support, err = checkedGovernorAdd(support, unallocated)
			if err != nil {
				return GovernorDemand{}, err
			}
			unit := units[strings.ToLower(demand.BestID)]
			if unit.ShieldHunger > 0 {
				// Both source operands are integral BEFORE floor is called. Go division's
				// signed truncation preserves even negative source-budget intermediates.
				demand.Maximum = support / unit.ShieldHunger
				consumed, err := checkedGovernorMultiply(demand.Maximum, unit.ShieldHunger)
				if err != nil {
					return GovernorDemand{}, err
				}
				unallocated, err = checkedGovernorSubtract(support, consumed)
				if err != nil {
					return GovernorDemand{}, err
				}
			} else {
				demand.Maximum = support
				unallocated = support
			}
			demand.Desired, err = checkedGovernorSubtract(demand.Maximum, result.CurrentCounts[unit.ID])
			if err != nil {
				return GovernorDemand{}, err
			}
			maximumCost, err := checkedGovernorMultiply(demand.Maximum, unit.ShieldCost)
			if err != nil {
				return GovernorDemand{}, err
			}
			result.MaximumShieldCost, err = checkedGovernorAdd(result.MaximumShieldCost, maximumCost)
			if err != nil {
				return GovernorDemand{}, err
			}
			currentCost, err := checkedGovernorMultiply(result.CurrentCounts[unit.ID], unit.ShieldCost)
			if err != nil {
				return GovernorDemand{}, err
			}
			result.CurrentShieldCost, err = checkedGovernorAdd(result.CurrentShieldCost, currentCost)
			if err != nil {
				return GovernorDemand{}, err
			}
			continue
		}
		// Source settlers otherwise index m_currentUnitCount[-1]. No best type is a
		// genuine unavailable role, not a record to dereference or a guessed unit.
		if demand.BestID == "" {
			continue
		}
		current := result.CurrentCounts[demand.BestID]
		switch role {
		case RoleFreight:
			capacity := units[strings.ToLower(demand.BestID)].FreightPerUnit
			if capacity <= 0 {
				return GovernorDemand{}, fmt.Errorf("selected freight has no positive freight capacity")
			}
			wanted, err := checkedGovernorInteger(math.Ceil(input.NeededFreight / capacity))
			if err != nil {
				return GovernorDemand{}, err
			}
			demand.Desired, err = checkedGovernorSubtract(wanted, current)
			if err != nil {
				return GovernorDemand{}, err
			}
		case RoleSettler, RoleSpecial:
			demand.Desired, err = checkedGovernorSubtract(policy.DesiredCount, current)
			if err != nil {
				return GovernorDemand{}, err
			}
			if role == RoleSettler && demand.Desired > 0 {
				demand.Maximum = neededCities
			}
		case RoleSeaTransport:
			demand.Desired, err = checkedGovernorSubtract(policy.DesiredCount, current)
			if err != nil {
				return GovernorDemand{}, err
			}
			demand.Desired, err = checkedGovernorAdd(demand.Desired, input.NeededTransport)
			if err != nil {
				return GovernorDemand{}, err
			}
		case RoleAirTransport:
			// Exact source equality: negative sea demand also suppresses air fallback.
			if result.Roles[RoleSeaTransport].Desired == 0 {
				demand.Desired, err = checkedGovernorSubtract(policy.DesiredCount, current)
				if err != nil {
					return GovernorDemand{}, err
				}
			}
		}
	}
	for _, city := range input.Cities {
		complete := true
		for _, role := range []UnitRole{RoleOffense, RoleDefense, RoleRanged} {
			demand := &result.Roles[role]
			missing := demand.PerCityGarrison
			for _, typeID := range city.GarrisonUnitTypeIDs {
				if demand.BestID != "" && strings.EqualFold(typeID, demand.BestID) {
					var err error
					missing, err = checkedGovernorSubtract(missing, 1)
					if err != nil {
						return GovernorDemand{}, err
					}
				}
			}
			if missing > 0 {
				complete = false
				var err error
				demand.GarrisonMissing, err = checkedGovernorAdd(demand.GarrisonMissing, missing)
				if err != nil {
					return GovernorDemand{}, err
				}
			}
		}
		result.GarrisonComplete[city.ID] = complete
	}
	return result, nil
}
