package ai

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// EconomicForecastSource is an authenticated owner-only boundary, analogous to
// GovernorReplacementSource. Implementations bind identity/game/player/rules
// and exact current revision BEFORE invoking the canonical Inspector producer.
// No Inspector, State, foreign index or mutable probe crosses into AI.
type EconomicForecastSource interface {
	EconomicForecast(context.Context, ControllerIdentity, engine.OwnEconomicForecastRequest) (*engine.OwnEconomicForecast, error)
}

// EconomicForecastSourceFactory prepares one authenticated immutable snapshot
// per search/phase. Candidate probes must not re-read/reindex the entire game.
// The returned source exposes owned quotes only, never canonical state/indexes.
type EconomicForecastSourceFactory interface {
	PrepareEconomicForecastSource(context.Context, ControllerIdentity, int64, int) (EconomicForecastSource, error)
}

var ErrEconomicForecastUnavailable = errors.New("current own economic forecast unavailable")

func economicRequestCopy(request engine.OwnEconomicForecastRequest) engine.OwnEconomicForecastRequest {
	if request.Social != nil {
		value := *request.Social
		request.Social = &value
	}
	if request.Specialists != nil {
		counts := make(map[string]int, len(request.Specialists))
		for kind, count := range request.Specialists {
			counts[kind] = count
		}
		request.Specialists = counts
	}
	return request
}

type economicObservedCity struct {
	population int
	counts     map[string]int
	current    bool
}

type ownedEconomicReader struct {
	version  string
	identity ControllerIdentity
	revision int64
	turn     int
	source   EconomicForecastSource
	own      map[string]economicObservedCity
}

// Prepare the owner roster once per native search/assignment, not per probe.
func prepareOwnedEconomicReader(ctx context.Context, input ControllerInput, source EconomicForecastSource) (*ownedEconomicReader, error) {
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return nil, err
	}
	if source == nil || input.Projection.Contract == nil || input.Projection.Contract.Version != 2 {
		return nil, nil
	}
	own := make(map[string]economicObservedCity)
	for _, city := range input.Projection.Cities {
		if city.OwnerID != input.Projection.ViewerPlayerID {
			continue
		}
		if _, duplicate := own[city.ID]; duplicate {
			return nil, fmt.Errorf("duplicate own economic city")
		}
		copy := economicRequestCopy(engine.OwnEconomicForecastRequest{Specialists: city.Specialists})
		own[city.ID] = economicObservedCity{population: city.Population, counts: copy.Specialists, current: !city.Stale && city.Observed == input.Projection.Turn && city.Population > 0}
	}
	return &ownedEconomicReader{identity: input.Identity(), revision: input.Projection.Revision, turn: input.Projection.Turn, source: source, own: own}, nil
}

func (r *ownedEconomicReader) query(ctx context.Context, cityID string, counts map[string]int, social *engine.EconomicSocialSettings) (*engine.OwnEconomicForecast, error) {
	if ctx == nil {
		return nil, fmt.Errorf("economic query requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, nil
	}
	if cityID != "" {
		if city, ok := r.own[cityID]; !ok || !city.current {
			return nil, nil
		}
	} else {
		for _, city := range r.own {
			if !city.current {
				return nil, nil
			}
		}
	}
	version := r.version
	if version == "" {
		version = engine.SharedEconomicForecastVersion
	}
	request := engine.OwnEconomicForecastRequest{Version: version, PlayerID: r.identity.PlayerID, Revision: r.revision, Turn: r.turn, RulesHash: r.identity.RulesHash, CityID: cityID, Specialists: counts, Social: social}
	request = economicRequestCopy(request)
	quote, err := r.source.EconomicForecast(ctx, r.identity, economicRequestCopy(request))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if quote == nil {
		return nil, nil
	}
	if !reflect.DeepEqual(quote.Request, request) || social != nil && quote.Social != *social {
		return nil, fmt.Errorf("foreign/stale/substituted own economic forecast")
	}
	for _, value := range []int{quote.Social.Workday, quote.Social.Wages, quote.Social.Rations} {
		if value < -2 || value > 2 {
			return nil, fmt.Errorf("invalid forecast social setting")
		}
	}
	seen := make(map[string]bool, len(quote.Cities))
	for _, city := range quote.Cities {
		observed, ok := r.own[city.ID]
		population := observed.population
		if !ok || seen[city.ID] || city.Population != population || cityID != "" && city.ID != cityID {
			return nil, fmt.Errorf("foreign/incomplete own economic city roster")
		}
		seen[city.ID] = true
		total := 0
		for kind, count := range city.Specialists {
			if !ownedSpecialistKind(kind) || count < 0 || count > population-total {
				return nil, fmt.Errorf("invalid forecast population")
			}
			total += count
		}
		expected := observed.counts
		if counts != nil {
			expected = counts
		}
		if !sameOwnedSpecialists(city.Specialists, expected) {
			return nil, fmt.Errorf("substituted current/absolute specialist forecast")
		}
		for _, value := range []int{city.ProducedFood, city.NetFood, city.GrossProduction, city.NetProduction, city.GrossGold, city.NetGold, city.WagesNeeded, city.BuildingUpkeep, city.Happiness} {
			if int64(value) < -(1<<53) || int64(value) > 1<<53 {
				return nil, fmt.Errorf("forecast metric exceeds exact range")
			}
		}
	}
	want := len(r.own)
	if cityID != "" {
		want = 1
	}
	if len(seen) != want {
		return nil, fmt.Errorf("incomplete own economic census")
	}
	return quote, nil
}

func ownedSpecialistKind(kind string) bool {
	switch kind {
	case "POP_ENTERTAINER", "POP_FARMER", "POP_LABORER", "POP_MERCHANT", "POP_SCIENTIST", "POP_SLAVE":
		return true
	}
	return false
}
func sameOwnedSpecialists(a, b map[string]int) bool {
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	for k, v := range b {
		if a[k] != v {
			return false
		}
	}
	return true
}

type OwnedSliderAssessment struct {
	Known   bool
	Version string
	// KnownTests labels each independent predicate. Unknown Gold is not a
	// false economic test; the complete native search must wait, not optimize it.
	KnownTests    retail.SliderTests
	Tests         retail.SliderTests
	NetProduction int64
	// Nil when cash bookkeeping is unavailable. Never publish a pretax model
	// as projected actual treasury, even if other resource predicates are known.
	Assessment *retail.SliderEconomicAssessment
}

// AssessOwnedSliderEconomy connects the native TestSliderSettings assessment to
// fresh actual SHARED resource mechanics. Shared-v1 does not close monetary
// bookkeeping: resource predicates remain independently known, cash assessment
// stays nil and native slider search cannot proceed. Expectation/policy must
// come from the active phase. No supplied city economics are accepted.
func AssessOwnedSliderEconomy(ctx context.Context, input ControllerInput, source EconomicForecastSource, setting retail.SliderSetting, expect retail.SliderExpectations, policy retail.SliderEconomyPolicy) (OwnedSliderAssessment, error) {
	reader, err := prepareOwnedEconomicReader(ctx, input, source)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	return assessOwnedSliderEconomy(ctx, reader, setting, expect, policy)
}

func assessOwnedSliderEconomy(ctx context.Context, reader *ownedEconomicReader, setting retail.SliderSetting, expect retail.SliderExpectations, policy retail.SliderEconomyPolicy) (OwnedSliderAssessment, error) {
	actual := func(e, d int64) (int, error) {
		if e < math.MinInt32 || e > math.MaxInt32 || d < math.MinInt32 || d > math.MaxInt32 || e-d < -2 || e-d > 2 {
			return 0, fmt.Errorf("invalid source expectation-relative slider")
		}
		return int(e - d), nil
	}
	work, err := actual(expect.Production, setting.Production)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	wages, err := actual(expect.Gold, setting.Gold)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	rations, err := actual(expect.Food, setting.Food)
	if err != nil {
		return OwnedSliderAssessment{}, err
	}
	quote, err := reader.query(ctx, "", nil, &engine.EconomicSocialSettings{Workday: work, Wages: wages, Rations: rations})
	if err != nil || quote == nil {
		return OwnedSliderAssessment{}, err
	}
	// Shared-v1 does not close advanceTreasury's actual science/conversion,
	// difficulty, other owner income, maintenance and upkeep flow. Pretax
	// specialist benefit metrics cannot establish its GOLD predicate. Preserve
	// independently known resource tests and leave the monetary assessment nil.
	if quote.CashAvailable {
		return OwnedSliderAssessment{}, fmt.Errorf("shared-v1 cannot certify cash bookkeeping")
	}
	if quote.FranchiseProduction < 0 || quote.ReadinessCost < 0 || policy.MinimumHappiness < -(1<<53) || policy.MinimumHappiness > 1<<53 {
		return OwnedSliderAssessment{}, fmt.Errorf("invalid shared resource assessment")
	}
	result := OwnedSliderAssessment{Version: engine.SharedEconomicForecastVersion, KnownTests: retail.SliderTests{Production: true, Food: true, Happiness: true}, Tests: retail.SliderTests{Food: true, Happiness: true}, NetProduction: int64(quote.FranchiseProduction)}
	for _, city := range quote.Cities {
		if int64(city.NetProduction) > (1<<53)-result.NetProduction || city.NetProduction < 0 {
			return OwnedSliderAssessment{}, fmt.Errorf("invalid/overflowed own production")
		}
		result.NetProduction += int64(city.NetProduction)
		if city.NetFood < 0 {
			result.Tests.Food = false
		}
		if float64(city.Happiness) < float64(policy.MinimumHappiness) {
			result.Tests.Happiness = false
		}
	}
	result.Tests.Production = result.NetProduction >= int64(quote.ReadinessCost)
	return result, nil
}

// Unknown forecasts abort the native search instead of masquerading as failed
// zero-valued economic tests. Each candidate is recomputed from one fresh basis.
func OwnedSliderEvaluator(ctx context.Context, input ControllerInput, source EconomicForecastSource, expect retail.SliderExpectations, policy retail.SliderEconomyPolicy) (retail.SliderEvaluator, error) {
	reader, err := prepareOwnedEconomicReader(ctx, input, source)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, setting retail.SliderSetting) (retail.SliderTests, error) {
		result, err := assessOwnedSliderEconomy(ctx, reader, setting, expect, policy)
		if err != nil {
			return retail.SliderTests{}, err
		}
		if !result.Known {
			return retail.SliderTests{}, ErrEconomicForecastUnavailable
		}
		return result.Tests, nil
	}, nil
}
