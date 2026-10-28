package retail

import (
	"context"
	"fmt"
	"math"
)

type SpecialistKind int

const (
	SpecialistEntertainer SpecialistKind = iota
	SpecialistFarmer
	SpecialistLaborer
	SpecialistMerchant
	SpecialistScientist
)

// Counts exclude slaves, which remain reserved and cannot be reassigned.
type SpecialistCounts [5]int64

// MinimumWorkers must come from a feasible own-city food-worker calculation.
// MaximumWorkers is productive-radius capacity, not total population capacity.
type SpecialistFacts struct {
	Population, Slaves, MinimumWorkers, MaximumWorkers int64
	Entertainers                                       EntertainerBounds
	Existing                                           SpecialistCounts
	// Availability means the source GetBestSpecialist result was strictly >0.
	Available [5]bool
}
type SpecialistRule struct {
	Fraction float64
	Percent  [5]float64
}
type SpecialistMetric int

const (
	SpecialistFood       SpecialistMetric = iota // ProcessFood: produced food
	SpecialistProduction                         // ProcessProduction(true): gross city production
	SpecialistCommerce                           // CollectOtherTrade(true,false): gross city gold
)

// SpecialistEvaluator is a read-only own-city forecast. Counts are absolute,
// owned value arrays; evaluators must not mutate authoritative stores or RNG.
type SpecialistEvaluator func(context.Context, SpecialistMetric, SpecialistCounts) (float64, error)
type SpecialistAssignment struct {
	Counts                       SpecialistCounts
	Budget, Workers, IdleWorkers int64
	// Feasible certifies legal population assignment, not a forecast of actual
	// food/happiness sufficiency; the complete economic producer is separate.
	Feasible bool
}

// AssignSpecialists ports AssignPopulation's category chronology and benefit
// gates, with AI-014 absolute-count/population/retained-budget corrections. It
// neither executes commands nor supplies the still-required economic forecast.
func AssignSpecialists(ctx context.Context, facts SpecialistFacts, rule SpecialistRule, evaluate SpecialistEvaluator) (SpecialistAssignment, error) {
	if err := ctx.Err(); err != nil {
		return SpecialistAssignment{}, err
	}
	if err := validateSpecialistFacts(facts, rule); err != nil {
		return SpecialistAssignment{}, err
	}
	available := facts.Population - facts.Slaves
	unavailable := SpecialistAssignment{Workers: available, IdleWorkers: max(int64(0), available-facts.MaximumWorkers)}
	minimum := facts.Entertainers.Minimum
	if facts.MinimumWorkers > available || minimum > available-facts.MinimumWorkers || minimum > 0 && !facts.Available[SpecialistEntertainer] {
		return unavailable, nil
	}
	// Preserve source budget arithmetic/order where safe: floor discretionary
	// population first, then move citizens outside productive slots to the budget.
	rawBudget, err := checkedGovernorInteger(math.Floor(float64(facts.Population-facts.MinimumWorkers-minimum) * rule.Fraction))
	if err != nil {
		return SpecialistAssignment{}, err
	}
	maxWorkers := min(facts.MaximumWorkers, facts.Population)
	nonSpecialists := facts.Population - (rawBudget + minimum)
	if nonSpecialists > maxWorkers {
		rawBudget += nonSpecialists - maxWorkers
	}
	// The source can omit mandatory entertainers at budget zero or spend slave/
	// food-worker population. Neither is a valid population assignment.
	budget := min(max(rawBudget, minimum), available-facts.MinimumWorkers)
	plan := SpecialistAssignment{Budget: budget, Feasible: true}
	assigned := int64(0)
	retain := func(kind SpecialistKind) int64 { return min(facts.Existing[kind], budget-assigned) }
	desired := func(kind SpecialistKind) int64 {
		// Population/fractions were bounded to original sint32/finite [0,1] inputs.
		return min(int64(math.Ceil(float64(budget)*rule.Percent[kind])), budget-assigned)
	}
	entertainers := retain(SpecialistEntertainer)
	if facts.Available[SpecialistEntertainer] {
		entertainers = int64(math.Ceil(float64(budget) * rule.Percent[SpecialistEntertainer]))
		entertainers = max(minimum, min(entertainers, facts.Entertainers.Maximum))
		entertainers = min(entertainers, budget)
	}
	plan.Counts[SpecialistEntertainer] = entertainers
	assigned += entertainers
	probe := func(metric SpecialistMetric, counts SpecialistCounts) (float64, error) {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if evaluate == nil {
			return 0, fmt.Errorf("specialist assignment requires an own-city forecast")
		}
		result, err := evaluate(ctx, metric, counts)
		if err != nil {
			return 0, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if !finite(result) {
			return 0, fmt.Errorf("nonfinite specialist forecast")
		}
		return result, nil
	}
	for _, step := range []struct {
		kind   SpecialistKind
		metric SpecialistMetric
	}{{SpecialistFarmer, SpecialistFood}, {SpecialistLaborer, SpecialistProduction}, {SpecialistMerchant, SpecialistCommerce}} {
		count := desired(step.kind)
		accepted := retain(step.kind)
		if facts.Available[step.kind] && assigned < budget && count > 0 {
			before, err := probe(step.metric, plan.Counts)
			if err != nil {
				return SpecialistAssignment{}, err
			}
			candidate := plan.Counts
			candidate[step.kind] = count
			after, err := probe(step.metric, candidate)
			if err != nil {
				return SpecialistAssignment{}, err
			}
			switch {
			case after > before:
				accepted = count
			case after < before:
				accepted = 0
			}
		}
		// Equality/unavailable/zero-proposal source branches retain original counts.
		// Unlike the source, every retained citizen is capped and accounted before
		// evaluating the next category. Forecasts always use the accepted absolute set.
		plan.Counts[step.kind] = accepted
		assigned += accepted
	}
	scientists := retain(SpecialistScientist)
	if count := desired(SpecialistScientist); facts.Available[SpecialistScientist] && assigned < budget && count > 0 {
		scientists = count
	}
	plan.Counts[SpecialistScientist] = scientists
	assigned += scientists
	plan.Workers = available - assigned
	// MaxWorkers is productive-radius capacity, not an authorization to delete
	// citizens or invent an unavailable specialist when percentages leave a gap.
	plan.IdleWorkers = max(int64(0), plan.Workers-maxWorkers)
	return plan, nil
}
func validateSpecialistFacts(facts SpecialistFacts, rule SpecialistRule) error {
	if facts.Population < 0 || facts.Population > math.MaxInt32 || facts.Slaves < 0 || facts.Slaves > facts.Population || facts.MinimumWorkers < 0 || facts.MinimumWorkers > math.MaxInt32 || facts.MaximumWorkers < 0 || facts.MaximumWorkers > math.MaxInt32 || facts.Entertainers.Minimum < 0 || facts.Entertainers.Maximum < facts.Entertainers.Minimum || facts.Entertainers.Maximum > math.MaxInt32 {
		return fmt.Errorf("invalid specialist population/bounds")
	}
	total := facts.Slaves
	for _, count := range facts.Existing {
		if count < 0 || count > facts.Population {
			return fmt.Errorf("invalid existing specialist count")
		}
		total += count
	}
	if total > facts.Population {
		return fmt.Errorf("existing specialists exceed population")
	}
	if !finite(rule.Fraction) || rule.Fraction < 0 || rule.Fraction > 1 {
		return fmt.Errorf("invalid specialist fraction")
	}
	for _, percent := range rule.Percent {
		if !finite(percent) || percent < 0 || percent > 1 {
			return fmt.Errorf("invalid specialist percentage")
		}
	}
	return nil
}
