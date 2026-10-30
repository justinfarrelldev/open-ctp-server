package retail

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type GovernmentFact struct {
	ID                string
	Enabled, Obsolete bool
	CityLimit         int64
}

func SelectGovernment(order []string, facts []GovernmentFact, cities int64) (string, error) {
	if cities < 0 {
		return "", fmt.Errorf("invalid government city count")
	}
	index, err := governorIndex(facts, func(f GovernmentFact) string { return f.ID })
	if err != nil {
		return "", err
	}
	if err := governorReferences(order, index); err != nil {
		return "", err
	}
	for _, id := range order {
		fact := index[strings.ToLower(id)]
		if fact.Enabled && !fact.Obsolete && fact.CityLimit >= cities {
			return fact.ID, nil
		}
	}
	return "", nil
}

type ResearchAdvance struct {
	ID           string
	Researchable bool
}
type ResearchTrust struct{ Chaotic, Lawful bool }
type ResearchStop struct {
	PartnerOrdinal int
	AdvanceID      string
	Active         bool
	Duration       int
}

func SelectResearch(order []string, facts []ResearchAdvance, stops []ResearchStop, trust ResearchTrust) (string, error) {
	index, err := governorIndex(facts, func(f ResearchAdvance) string { return f.ID })
	if err != nil {
		return "", err
	}
	if err := governorReferences(order, index); err != nil {
		return "", err
	}
	stops = cloneScheduleSlice(stops)
	seen := make(map[int]bool)
	for _, stop := range stops {
		if stop.PartnerOrdinal < 0 || seen[stop.PartnerOrdinal] {
			return "", fmt.Errorf("invalid/duplicate stop-research partner")
		}
		seen[stop.PartnerOrdinal] = true
		// Source never reads unused proposal arguments for inactive matrix slots
		// or the excluded barbarian partner; do not demand a fabricated advance.
		if !stop.Active || stop.PartnerOrdinal == 0 {
			continue
		}
		if _, ok := index[strings.ToLower(stop.AdvanceID)]; !ok || stop.Duration < 0 {
			return "", fmt.Errorf("stop-research references missing advance/duration")
		}
	}
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].PartnerOrdinal < stops[j].PartnerOrdinal })
	for _, id := range order {
		advance := index[strings.ToLower(id)]
		if !advance.Researchable {
			continue
		}
		blocked := false
		duration := 0
		for _, stop := range stops {
			if stop.PartnerOrdinal > 0 && stop.Active && strings.EqualFold(stop.AdvanceID, advance.ID) {
				blocked = true
				duration = stop.Duration
				break
			}
		}
		// Preserve the exact source else-if chain, including lawful falling through
		// to the generic >20 test when the >50 clause did not match.
		if blocked && ResearchStopBlocks(trust, duration) {
			continue
		}
		return advance.ID, nil
	}
	// Never propagate SetResearch's -1/unavailable-final-record bug. Exhaustion
	// does not itself justify inventing an unsupported science-tax command.
	return "", nil
}

// ResearchStopBlocks is the exact source else-if predicate, independent of
// native partner identity/order. Consumers with unknown order may compare ALL
// possible first matching outcomes without fabricating a source player slot.
func ResearchStopBlocks(trust ResearchTrust, duration int) bool {
	return !trust.Chaotic && !(trust.Lawful && duration > 50) && duration <= 20
}

type BuildAvailability struct {
	ID                       string
	Player, City, BeingBuilt bool
}

func SelectUnitBuild(order []string, facts []BuildAvailability, requireCity bool) (string, error) {
	index, err := governorIndex(facts, func(f BuildAvailability) string { return f.ID })
	if err != nil {
		return "", err
	}
	if err := governorReferences(order, index); err != nil {
		return "", err
	}
	for i := len(order) - 1; i >= 0; i-- {
		fact := index[strings.ToLower(order[i])]
		if fact.Player && (!requireCity || fact.City) {
			return fact.ID, nil
		}
	}
	return "", nil
}
func SelectBuildingBuild(order []string, facts []BuildAvailability) (string, error) {
	return selectForwardBuild(order, facts, false)
}
func SelectWonderBuild(order []string, facts []BuildAvailability) (string, error) {
	return selectForwardBuild(order, facts, true)
}
func selectForwardBuild(order []string, facts []BuildAvailability, wonder bool) (string, error) {
	index, err := governorIndex(facts, func(f BuildAvailability) string { return f.ID })
	if err != nil {
		return "", err
	}
	if err := governorReferences(order, index); err != nil {
		return "", err
	}
	for _, id := range order {
		fact := index[strings.ToLower(id)]
		if fact.City && (!wonder || !fact.BeingBuilt) {
			return fact.ID, nil
		}
	}
	return "", nil
}
func SelectReadiness(configured *int) (int, error) {
	if configured == nil || *configured < 0 || *configured > 2 {
		return 0, fmt.Errorf("missing/invalid original strategy readiness")
	}
	return *configured, nil
}
func governorIndex[T any](facts []T, id func(T) string) (map[string]T, error) {
	index := make(map[string]T, len(facts))
	for _, fact := range facts {
		key := strings.ToLower(id(fact))
		if strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("governor fact has no identity")
		}
		if _, exists := index[key]; exists {
			return nil, fmt.Errorf("duplicate governor fact %q", key)
		}
		index[key] = fact
	}
	return index, nil
}
func governorReferences[T any](order []string, index map[string]T) error {
	for _, id := range order {
		if _, ok := index[strings.ToLower(id)]; !ok {
			return fmt.Errorf("governor list references missing record %q", id)
		}
	}
	return nil
}

type RushBudget struct {
	Savings        int64
	Expenses       []int64
	ReservePercent float64
	ThreatBonus    int64
}
type RushCity struct {
	ID         string
	Ordinal    uint64
	Turns      int64
	ThreatRank float64
	Cost       int64
}

func checkedGovernorAdd(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, fmt.Errorf("governor integer addition overflow")
	}
	return a + b, nil
}
func checkedGovernorInteger(value float64) (int64, error) {
	if !finite(value) || value >= math.Ldexp(1, 63) || value < -math.Ldexp(1, 63) {
		return 0, fmt.Errorf("governor numeric conversion overflow")
	}
	return int64(math.Trunc(value)), nil
}
func checkedGovernorSubtract(a, b int64) (int64, error) {
	if b > 0 && a < math.MinInt64+b || b < 0 && a > math.MaxInt64+b {
		return 0, fmt.Errorf("governor integer subtraction overflow")
	}
	return a - b, nil
}

// PlanRushBuys returns suggestions only. Prices/ownership/budget must be
// revalidated after every command by the ordinary authoritative gateway.
func PlanRushBuys(budget RushBudget, cities []RushCity) ([]string, error) {
	if !finite(budget.ReservePercent) {
		return nil, fmt.Errorf("invalid rush-buy reserve coefficient")
	}
	var expenses int64
	for _, expense := range budget.Expenses {
		var err error
		expenses, err = checkedGovernorAdd(expenses, expense)
		if err != nil {
			return nil, err
		}
	}
	reserve, err := checkedGovernorInteger(float64(expenses) * budget.ReservePercent)
	if err != nil {
		return nil, err
	}
	remaining, err := checkedGovernorSubtract(budget.Savings, reserve)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		city     RushCity
		priority int64
	}
	var candidates []candidate
	seen := make(map[string]bool)
	for _, city := range cities {
		if strings.TrimSpace(city.ID) == "" || seen[city.ID] || city.Turns < 0 || city.Cost < 0 || !finite(city.ThreatRank) || city.ThreatRank < 0 || city.ThreatRank > 1 {
			return nil, fmt.Errorf("invalid/duplicate rush-buy city/quote")
		}
		seen[city.ID] = true
		if city.Turns <= 1 {
			continue
		}
		modifier, err := checkedGovernorInteger(math.Ceil(1 - city.ThreatRank*float64(budget.ThreatBonus)))
		if err != nil {
			return nil, err
		}
		priority, err := checkedGovernorAdd(city.Turns, modifier)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate{city, priority})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority < candidates[j].priority
		}
		if candidates[i].city.Ordinal != candidates[j].city.Ordinal {
			return candidates[i].city.Ordinal < candidates[j].city.Ordinal
		}
		return candidates[i].city.ID < candidates[j].city.ID
	})
	var chosen []string
	for _, candidate := range candidates {
		remaining, err = checkedGovernorSubtract(remaining, candidate.city.Cost)
		if err != nil {
			return nil, err
		}
		if remaining < 0 {
			break
		}
		chosen = append(chosen, candidate.city.ID)
	}
	return chosen, nil
}
