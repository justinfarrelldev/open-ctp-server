package engine

import (
	"errors"
	"sort"
)

// ProductionError carries a deliberately coarse public reason. Detail is private:
// prerequisite failures must not identify hidden wonders, cities or their owners.
type ProductionError struct {
	Code   string
	Detail error
}

func (e *ProductionError) Error() string { return e.Detail.Error() }
func (e *ProductionError) Unwrap() error { return e.Detail }
func productionFailure(code, detail string) error {
	return &ProductionError{Code: code, Detail: errors.New(detail)}
}

// ProductionOptions is an exact-state append query, not authorization for an
// arbitrary replacement. Whole edits revalidate all retained entries in order.
// Items is always an array; complete-empty differs from unavailable.
type ProductionOptions struct {
	Revision           int64                         `json:"revision"`
	CityID             string                        `json:"city_id"`
	ContentHash        string                        `json:"content_hash"`
	Operation          string                        `json:"operation"`
	Status             string                        `json:"status"`
	Items              []ProductionItem              `json:"items"`
	CandidateForecasts *ProductionCandidateForecasts `json:"candidate_forecasts,omitempty"`
}

// ProductionOptions requires an owned city. Callers must additionally enforce
// phase/controller authorization before publishing a complete result.
func (i *Inspector) ProductionOptions(cityID, actor string, authorized bool) *ProductionOptions {
	return i.productionOptionsWithForecasts(cityID, actor, authorized, false)
}

// InspectProductionReplacement compiles the pinned rules without constructing
// unrelated world-coordinate/city inspection indexes for one queue query.
func InspectProductionReplacement(state State, cityID, actor string, authorized bool) (*ProductionOptions, error) {
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		return nil, err
	}
	inspector := &Inspector{state: state, runtime: runtime}
	return inspector.productionOptions(cityID, actor, authorized, true), nil
}

// ProductionReplacementOptions queries ONE fresh entry after clearing this own
// city's queue. It is not append permission or arbitrary whole-edit authority.
// The ordinary edit command still revalidates every entry and head-change loss.
func (i *Inspector) ProductionReplacementOptions(cityID, actor string, authorized bool) *ProductionOptions {
	return i.productionOptionsWithForecasts(cityID, actor, authorized, true)
}

func (i *Inspector) productionOptionsWithForecasts(cityID, actor string, authorized, replacement bool) *ProductionOptions {
	result := i.productionOptions(cityID, actor, authorized, replacement)
	if result != nil && result.Status == "complete" {
		city, _ := cityByID(i.state, cityID) // A complete query already verified ownership.
		result.CandidateForecasts = i.productionCandidateForecasts(*city, actor, result.Items)
	}
	return result
}

func (i *Inspector) productionOptions(cityID, actor string, authorized bool, replacement bool) *ProductionOptions {
	if i == nil {
		return nil
	}
	state := i.state
	city, ok := cityByID(state, cityID)
	if !ok || city.OwnerID != actor {
		return nil
	}
	result := &ProductionOptions{Revision: i.state.Revision, CityID: cityID, ContentHash: i.state.Rules.ContentHash, Operation: "append", Status: "unavailable", Items: []ProductionItem{}}
	if replacement {
		result.Operation = "replace"
	}
	if !authorized || i.runtime == nil {
		return result
	}
	if replacement {
		state.Cities = append([]City(nil), i.state.Cities...)
		city, _ = cityByID(state, cityID)
		city.Queue = nil
	}
	// Validate existing entries once, without allocating identities or cloning the
	// world for each possible item. The prefix preserves ordered duplicate checks.
	build := i.playerBuildFactsFor(actor)
	prefix := *city
	for index, retained := range city.Queue {
		prefix.Queue = city.Queue[:index]
		retained.EntryID = ""
		if _, err := validateProductionAppendPrepared(state, actor, prefix, retained, i.runtime, build); err != nil {
			return result
		}
	}
	result.Status = "complete"
	if len(city.Queue) >= MaxProductionQueueEntries {
		return result
	}
	for _, id := range i.productionCandidateIDs() {
		item, err := canonicalProductionItem(i.runtime, id)
		if err != nil {
			continue
		}
		item, err = validateProductionAppendPrepared(state, actor, *city, item, i.runtime, build)
		if err == nil {
			result.Items = append(result.Items, item)
		}
	}
	return result
}

// Static catalogue enumeration belongs to this immutable pinned Inspector, not
// each city/append/replacement query. Eligibility STILL runs for every candidate
// against the current city/retained prefix; this list never grants permission.
// The private slice is only iterated internally, never returned in a DTO.
func (i *Inspector) productionCandidateIDs() []string {
	if i.runtime == nil {
		return nil
	}
	i.productionCandidatesOnce.Do(func() {
		ids := make(map[string]bool, len(i.runtime.Units)+len(i.runtime.Production))
		for _, item := range i.runtime.Units {
			ids[item.ID] = true
		}
		for _, item := range i.runtime.Production {
			ids[item.ID] = true
		}
		i.productionCandidates = make([]string, 0, len(ids))
		for id := range ids {
			i.productionCandidates = append(i.productionCandidates, id)
		}
		sort.Strings(i.productionCandidates)
	})
	return i.productionCandidates
}
