package retail

import (
	"fmt"
	"math"
	"strings"
)

type PopulationRule struct {
	ID          string
	Criteria    CityCriteria
	Top, Bottom *float64
}

func SelectPopulationRule(rules []PopulationRule, ranks CityRanks) (string, error) {
	if err := validateCityRanks(ranks); err != nil {
		return "", err
	}
	const allowed = CityProduction | CityGrowth | CityCommerce | CityDefault
	for _, rule := range rules {
		if strings.TrimSpace(rule.ID) == "" || rule.Criteria == 0 || rule.Criteria&^allowed != 0 || rule.Top != nil && !finite(*rule.Top) || rule.Bottom != nil && !finite(*rule.Bottom) {
			return "", fmt.Errorf("invalid population rule")
		}
	}
	for _, rule := range rules {
		rank := 0.0
		switch {
		case rule.Criteria&CityProduction != 0:
			rank = ranks.Production
		case rule.Criteria&CityGrowth != 0:
			rank = ranks.Growth
		case rule.Criteria&CityCommerce != 0:
			rank = ranks.Commerce
		case rule.Criteria&CityDefault != 0:
			return rule.ID, nil
		}
		// Unlike build-sequence matching, both windows must hold here.
		if (rule.Top == nil || rank >= 1-*rule.Top) && (rule.Bottom == nil || rank <= *rule.Bottom) {
			return rule.ID, nil
		}
	}
	if len(rules) == 0 {
		return "", nil
	}
	return rules[len(rules)-1].ID, nil
}

type EntertainerFacts struct {
	Available                                     bool
	Happiness                                     float64
	Existing, PerSpecialist, RiotLevel, VeryHappy int64
}
type EntertainerBounds struct{ Minimum, Maximum int64 }

func ComputeEntertainerBounds(facts EntertainerFacts) (EntertainerBounds, error) {
	if !facts.Available {
		return EntertainerBounds{}, nil
	}
	if facts.Existing < 0 || facts.PerSpecialist <= 0 || !finite(facts.Happiness) || facts.Happiness < math.MinInt32 || facts.Happiness > math.MaxInt32 {
		return EntertainerBounds{}, fmt.Errorf("invalid entertainer happiness/count/capacity")
	}
	// The source first assigns double city happiness to a sint32 local.
	current := int64(math.Trunc(facts.Happiness))
	boundary := func(threshold int64) (int64, error) {
		delta, err := checkedGovernorSubtract(threshold, current)
		if err != nil {
			return 0, err
		}
		ratio := float64(delta) / float64(facts.PerSpecialist)
		rounded := math.Ceil(ratio)
		if ratio < 0 {
			rounded = math.Floor(ratio)
		}
		change, err := checkedGovernorInteger(rounded)
		if err != nil {
			return 0, err
		}
		count, err := checkedGovernorAdd(facts.Existing, change)
		if err != nil {
			return 0, err
		}
		return max(int64(0), count), nil
	}
	minimum, err := boundary(facts.RiotLevel)
	if err != nil {
		return EntertainerBounds{}, err
	}
	maximum, err := boundary(facts.VeryHappy)
	if err != nil {
		return EntertainerBounds{}, err
	}
	return EntertainerBounds{minimum, maximum}, nil
}

type FoodWorkerRing struct{ Population, MaxWorkers, SquaredRadius, FullFood, PartialFood int64 }
type FoodWorkerNeed struct {
	Count    int64
	Feasible bool
	Ring     int
}

// ComputeFoodWorkers ports radius selection/interpolation. Infeasible food does
// not authorize extra population or an invalid float-to-integer conversion. The
// caller must handle Feasible=false, not treat a capped count as solved starvation.
func ComputeFoodWorkers(required float64, population int64, rings []FoodWorkerRing) (FoodWorkerNeed, error) {
	if population < 0 || !finite(required) || required < 0 {
		return FoodWorkerNeed{}, fmt.Errorf("invalid population/food consumption")
	}
	if required == 0 {
		return FoodWorkerNeed{Feasible: true, Ring: -1}, nil
	}
	if len(rings) == 0 {
		return FoodWorkerNeed{Ring: -1}, nil
	}
	for i, ring := range rings {
		if ring.Population < 0 || ring.MaxWorkers < 0 || ring.SquaredRadius < 0 || i > 0 && ring.MaxWorkers < rings[i-1].MaxWorkers {
			return FoodWorkerNeed{}, fmt.Errorf("invalid food-worker radius")
		}
	}
	selected := len(rings) - 1
	for i, ring := range rings {
		food, err := checkedGovernorAdd(ring.FullFood, ring.PartialFood)
		if err != nil {
			return FoodWorkerNeed{}, err
		}
		if float64(food) > required || ring.Population > population {
			selected = i
			break
		}
	}
	ring := rings[selected]
	base := int64(0)
	if selected > 0 && rings[selected-1].SquaredRadius > 0 {
		base = rings[selected-1].MaxWorkers
	}
	maximum := min(population, ring.MaxWorkers)
	if ring.PartialFood <= 0 {
		if float64(ring.FullFood) >= required {
			return FoodWorkerNeed{Count: min(maximum, base), Feasible: base <= maximum, Ring: selected}, nil
		}
		return FoodWorkerNeed{Count: maximum, Ring: selected}, nil
	}
	span, err := checkedGovernorSubtract(ring.MaxWorkers, base)
	if err != nil {
		return FoodWorkerNeed{}, err
	}
	utilization := (required - float64(ring.FullFood)) / float64(ring.PartialFood)
	partial, err := checkedGovernorInteger(math.Ceil(utilization * float64(span)))
	if err != nil {
		return FoodWorkerNeed{}, err
	}
	workers, err := checkedGovernorAdd(base, partial)
	if err != nil {
		return FoodWorkerNeed{}, err
	}
	feasible := utilization <= 1 && workers <= maximum
	return FoodWorkerNeed{Count: max(int64(0), min(maximum, workers)), Feasible: feasible, Ring: selected}, nil
}
