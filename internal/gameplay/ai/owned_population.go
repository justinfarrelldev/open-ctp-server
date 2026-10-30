package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

var ownedSpecialistNames = [5]string{"POP_ENTERTAINER", "POP_FARMER", "POP_LABORER", "POP_MERCHANT", "POP_SCIENTIST"}

// Bounds are explicit remaining source-policy dependencies, NOT inferred native
// CitySizeDB/PopDB facts. A nil value is unknown. The fresh producer supplies
// actual population, reserved slaves, current counts and every benefit metric;
// this bridge does not claim to produce native bounds/availability or rank rules.
type OwnedPopulationBounds struct {
	MinimumWorkers, MaximumWorkers int64
	Entertainers                   retail.EntertainerBounds
	Available                      [5]bool
}

type OwnedPopulationDecision struct {
	Known      bool
	Version    string
	Assignment retail.SpecialistAssignment
	Command    *Candidate
}

func populationCounts(counts retail.SpecialistCounts, slaves int) map[string]int {
	result := make(map[string]int, 6)
	if slaves > 0 {
		result["POP_SLAVE"] = slaves
	}
	for index, count := range counts {
		if count > 0 {
			result[ownedSpecialistNames[index]] = int(count)
		}
	}
	return result
}

// PlanOwnedPopulation runs the source entertainer/farmer/laborer/merchant/science
// chronology against fresh, absolute, owner-only shared-mechanics forecasts.
// It emits only the ordinary absolute set-specialists body. Real acceptance and
// command/work CAS remain authoritative; proposing is never population progress.
func PlanOwnedPopulation(ctx context.Context, input ControllerInput, source EconomicForecastSource, cityID string, bounds *OwnedPopulationBounds, rule retail.SpecialistRule) (OwnedPopulationDecision, error) {
	var zero OwnedPopulationDecision
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	if bounds == nil {
		return zero, nil
	}
	reader, err := prepareOwnedEconomicReader(ctx, input, source)
	if err != nil {
		return zero, err
	}
	quote, err := reader.query(ctx, cityID, nil, nil)
	if err != nil || quote == nil {
		return zero, err
	}
	if cityID == "" || len(quote.Cities) != 1 {
		return zero, fmt.Errorf("population assignment requires one current owned city")
	}
	city := quote.Cities[0]
	facts := retail.SpecialistFacts{Population: int64(city.Population), Slaves: int64(city.Specialists["POP_SLAVE"]), MinimumWorkers: bounds.MinimumWorkers, MaximumWorkers: bounds.MaximumWorkers, Entertainers: bounds.Entertainers, Available: bounds.Available}
	for index, name := range ownedSpecialistNames {
		facts.Existing[index] = int64(city.Specialists[name])
	}
	evaluate := func(ctx context.Context, metric retail.SpecialistMetric, counts retail.SpecialistCounts) (float64, error) {
		candidate, err := reader.query(ctx, cityID, populationCounts(counts, int(facts.Slaves)), nil)
		if err != nil {
			return 0, err
		}
		if candidate == nil {
			return 0, ErrEconomicForecastUnavailable
		}
		switch metric {
		case retail.SpecialistFood:
			return float64(candidate.Cities[0].ProducedFood), nil
		case retail.SpecialistProduction:
			return float64(candidate.Cities[0].GrossProduction), nil
		case retail.SpecialistCommerce:
			return float64(candidate.Cities[0].GrossGold), nil
		default:
			return 0, fmt.Errorf("unsupported specialist forecast metric")
		}
	}
	assignment, err := retail.AssignSpecialists(ctx, facts, rule, evaluate)
	if err != nil {
		return zero, err
	}
	decision := OwnedPopulationDecision{Known: true, Version: engine.SharedEconomicForecastVersion, Assignment: assignment}
	next := populationCounts(assignment.Counts, int(facts.Slaves))
	if !assignment.Feasible || sameOwnedSpecialists(city.Specialists, next) {
		return decision, nil
	}
	for _, action := range input.Projection.LegalActions {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if action.Command != engine.CommandSetSpecialists || action.EntityID != cityID || action.TargetID != cityID {
			continue
		}
		// The advertised absolute current body certifies the ordinary action shape,
		// not private population authority. Never propagate caller effects/resources.
		var fields map[string]json.RawMessage
		var current engine.SetSpecialistsPayload
		if json.Unmarshal(action.Payload, &fields) != nil || len(fields) != 2 || fields["city_id"] == nil || fields["specialists"] == nil || json.Unmarshal(action.Payload, &current) != nil || current.CityID != cityID || !sameOwnedSpecialists(current.Specialists, city.Specialists) {
			return zero, fmt.Errorf("ordinary specialist advertisement lost current city/body binding")
		}
		payload, err := json.Marshal(engine.SetSpecialistsPayload{CityID: cityID, Specialists: next})
		if err != nil {
			return zero, err
		}
		decision.Command = &Candidate{Type: engine.CommandSetSpecialists, EntityID: cityID, TargetID: cityID, Payload: payload}
		return decision, nil
	}
	// A computed preference without an ordinary advertisement is not permission.
	return zero, nil
}
