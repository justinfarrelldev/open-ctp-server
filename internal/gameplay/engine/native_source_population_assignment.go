package engine

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

var nativePopulationKinds = [5]string{"POP_ENTERTAINER", "POP_FARMER", "POP_LABORER", "POP_MERCHANT", "POP_SCIENTIST"}

func nativeSourcePopulationRule(strategy *rules.OriginalAIEffectiveRecord, ranks retail.CityRanks) (retail.SpecialistRule, error) {
	if strategy == nil {
		return retail.SpecialistRule{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	elements := strategy.Elements("PopAssignmentElement")
	if len(elements) == 0 {
		return retail.SpecialistRule{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	ruleset := make([]retail.PopulationRule, 0, len(elements))
	values := make(map[string]retail.SpecialistRule, len(elements))
	for i, element := range elements {
		id := strconv.Itoa(i)
		rule := retail.PopulationRule{ID: id}
		for _, flag := range []struct {
			key string
			bit retail.CityCriteria
		}{{"ProductionCities", retail.CityProduction}, {"GrowthCities", retail.CityGrowth}, {"GoldCities", retail.CityCommerce}, {"Default", retail.CityDefault}} {
			if element.HasFlag(flag.key) {
				rule.Criteria |= flag.bit
			}
		}
		for _, bound := range []struct {
			key    string
			target **float64
		}{{"Top", &rule.Top}, {"Bottom", &rule.Bottom}} {
			if raw := element.FirstValue(bound.key); raw != "" {
				value, err := strconv.ParseFloat(raw, 64)
				if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
					return retail.SpecialistRule{}, fmt.Errorf("invalid population rank window")
				}
				*bound.target = &value
			}
		}
		assignment := retail.SpecialistRule{}
		fields := [6]string{"Specialists", "EntertainerPercent", "FarmerPercent", "LaborerPercent", "MerchantPercent", "ScientistPercent"}
		for n, key := range fields {
			value := 0.0
			if raw := element.FirstValue(key); raw != "" {
				var err error
				value, err = strconv.ParseFloat(raw, 64)
				if err != nil {
					return retail.SpecialistRule{}, err
				}
			}
			if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1 {
				return retail.SpecialistRule{}, fmt.Errorf("unsafe population assignment percentage")
			}
			if n == 0 {
				assignment.Fraction = value
			} else {
				assignment.Percent[n-1] = value
			}
		}
		ruleset = append(ruleset, rule)
		values[id] = assignment
	}
	id, err := retail.SelectPopulationRule(ruleset, ranks)
	if err != nil {
		return retail.SpecialistRule{}, err
	}
	value, ok := values[id]
	if !ok {
		return retail.SpecialistRule{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	return value, nil
}

// Ranks are0 for the actual retained Map callback's corrected own-singleton
// ranges. AI-001 excludes the source hidden-global fallback; AI-016 excludes
// finite extrema sentinels. This is not current-census repair or a claim that
// missing absolute production/growth/gold/maxima were0.
func nativeSourcePopulationPlan(ctx context.Context, state State, actor, cityID string, r *rules.RuntimeRules) (retail.SpecialistAssignment, error) {
	if ctx == nil || r == nil || r.NativeController == nil {
		return retail.SpecialistAssignment{}, ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil {
		return retail.SpecialistAssignment{}, err
	}
	if cursor == nil || cursor.MapAnalysis == nil || cursor.MapAnalysis.SingletonRankCityID != cityID || cursor.SourceRound == nil || cursor.MapAnalysis.Callback.PlayerRound != *cursor.SourceRound {
		return retail.SpecialistAssignment{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return retail.SpecialistAssignment{}, err
	}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return retail.SpecialistAssignment{}, err
	}
	rule, err := nativeSourcePopulationRule(strategy, retail.CityRanks{})
	if err != nil {
		return retail.SpecialistAssignment{}, err
	}
	inspector, err := NewInspectorContext(ctx, state)
	if err != nil {
		return retail.SpecialistAssignment{}, err
	}
	query := func(counts map[string]int) (*OwnEconomicCityForecast, error) {
		quote, err := inspector.OwnNativeEconomicForecast(ctx, OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: actor, CityID: cityID, Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash, Specialists: counts})
		if err != nil {
			return nil, err
		}
		if quote == nil || len(quote.Cities) != 1 || quote.Cities[0].NativePopulation == nil {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		return &quote.Cities[0], nil
	}
	quote, err := query(nil)
	if err != nil {
		return retail.SpecialistAssignment{}, err
	}
	bounds := quote.NativePopulation
	if !bounds.FoodWorkersFeasible {
		return retail.SpecialistAssignment{}, ErrNativeSourceTurnCallbacksUnavailable
	}
	facts := retail.SpecialistFacts{Population: int64(quote.Population), Slaves: int64(quote.Specialists["POP_SLAVE"]), MinimumWorkers: bounds.MinimumWorkers, MaximumWorkers: bounds.MaximumWorkers, Available: bounds.Available, Entertainers: retail.EntertainerBounds{Minimum: bounds.EntertainerMinimum, Maximum: bounds.EntertainerMaximum}}
	for n, key := range nativePopulationKinds {
		facts.Existing[n] = int64(quote.Specialists[key])
	}
	return retail.AssignSpecialists(ctx, facts, rule, func(_ context.Context, metric retail.SpecialistMetric, counts retail.SpecialistCounts) (float64, error) {
		candidate := map[string]int{"POP_SLAVE": int(facts.Slaves)}
		for n, key := range nativePopulationKinds {
			candidate[key] = int(counts[n])
		}
		quote, err := query(candidate)
		if err != nil {
			return 0, err
		}
		switch metric {
		case retail.SpecialistFood:
			return float64(quote.ProducedFood), nil
		case retail.SpecialistProduction:
			return float64(quote.GrossProduction), nil
		case retail.SpecialistCommerce:
			return float64(quote.GrossGold), nil
		}
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	})
}

func (s *nativeSourceResolutionSession) assignNativeSourcePopulations(ref NativeSourceCallbackReference) error {
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackAIFinishBegin, s.actor); err != nil {
		return err
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	if player.Controller != ControllerAI {
		return nil
	} // bounded disabled human branch
	ids, err := SourceActorCityRoster(*s.state, s.actor)
	if err != nil {
		return err
	}
	for _, id := range ids {
		city, _ := cityByID(*s.state, id)
		if city.NativeEconomy == nil || city.NativeEconomy.Size == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if city.NativeEconomy.Size.Index == 0 {
			continue
		}
		plan, err := nativeSourcePopulationPlan(s.ctx, *s.state, s.actor, id, s.runtime)
		if err != nil {
			return err
		}
		if !plan.Feasible {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		counts := map[string]int{"POP_SLAVE": city.Specialists["POP_SLAVE"]}
		for n, key := range nativePopulationKinds {
			if plan.Counts[n] < 0 || plan.Counts[n] > math.MaxInt16 {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			counts[key] = int(plan.Counts[n])
		}
		// Shared absolute assignment includes AI-014 population/slave conservation
		// correction and ChangeSpecialists' physical-radius goods recollection.
		if err = setSpecialistsContext(s.ctx, s.state, s.actor, SetSpecialistsPayload{CityID: id, Specialists: counts}, s.runtime); err != nil {
			return err
		}
		city, _ = cityByID(*s.state, id)
		city.NativeEconomy.TurnState.LastPopulationAssignment = copyMapValue(&ref)
	}
	return nil
}
