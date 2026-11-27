package engine

import (
	"context"
	"errors"
	"maps"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

type lockedSliderCity struct {
	population  int
	specialists map[string]int
}

var errLockedSliderFactsUnavailable = errors.New("locked slider facts unavailable")

// The optimizer runs inside the live callback with a private, actor-only
// reader. Prepare no speculative grid of settings: forecast only when
// the original ordered TestSliderSettings traversal requests a candidate.
func lockedNativeSliderSearch(in LockedNativeDecisionInput, observation lockedPolicyObservations) (EconomicSocialSettings, bool) {
	var zero EconomicSocialSettings
	ctx := context.Background()
	actor := in.Callback.Actor
	inspector := observation.inspector
	state := inspector.state
	owned := map[string]lockedSliderCity{}
	for _, city := range state.Cities {
		if city.OwnerID != actor {
			continue
		}
		if !observation.visible[city.TileID] || city.Population <= 0 {
			return zero, false
		}
		if _, exists := owned[city.ID]; exists {
			return zero, false
		}
		owned[city.ID] = lockedSliderCity{population: city.Population, specialists: city.Specialists}
	}
	for _, row := range observation.rows {
		id := state.Tiles[row].ID
		if i, ok := observation.memory[id]; ok && !observation.visible[id] {
			f := state.Fog[i]
			if f.CityID != "" && f.CityOwnerID == actor {
				return zero, false
			}
		}
	}
	_, strategy, err := in.Program.AdvanceRetainedStrategy(in.Cursor.CurrentStrategy, nil)
	if err != nil {
		return zero, false
	}
	policy, preferences, err := CompileNativeSliderPolicy(in.Program, strategy)
	if err != nil {
		return zero, false
	}
	expect := retail.SliderExpectations{Production: int64(in.Expectations.Workday), Gold: int64(in.Expectations.Wages), Food: int64(in.Expectations.Rations)}
	setting, err := retail.OptimizeSliderSettings(ctx, retail.SliderSetting{}, expect, preferences, func(c context.Context, s retail.SliderSetting) (retail.SliderTests, error) {
		social, e := NativeSliderProbeSocial(expect, s)
		if e != nil {
			return retail.SliderTests{}, e
		}
		request := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: actor, Revision: in.Revision, Turn: in.Turn, RulesHash: in.Callback.RulesHash, Social: &social}
		quote, e := inspector.OwnNativeEconomicForecast(c, request)
		if e != nil {
			return retail.SliderTests{}, e
		}
		if !lockedNativeSliderQuoteMatches(request, quote, owned) {
			return retail.SliderTests{}, errLockedSliderFactsUnavailable
		}
		assessment, e := AssessNativeSliderQuote(actor, quote, policy)
		if e != nil {
			return retail.SliderTests{}, e
		}
		if !assessment.Known {
			return retail.SliderTests{}, errLockedSliderFactsUnavailable
		}
		return assessment.Tests, nil
	})
	if err != nil {
		return zero, false
	}
	social, err := NativeSliderProbeSocial(expect, setting)
	return social, err == nil
}

// The numeric quote must describe the same CURRENT visible own-city cohort
// and assignments used by the existing owner forecast adapter. Do not fill
// missing or unobserved rows from live canonical statistics.
func lockedNativeSliderQuoteMatches(request OwnEconomicForecastRequest, quote *OwnEconomicForecast, owned map[string]lockedSliderCity) bool {
	if request.Social == nil || quote == nil || !reflect.DeepEqual(quote.Request, request) || quote.Social != *request.Social || len(owned) != len(quote.Cities) {
		return false
	}
	seen := map[string]bool{}
	for _, city := range quote.Cities {
		expected, ok := owned[city.ID]
		if !ok || seen[city.ID] || expected.population != city.Population || !maps.Equal(expected.specialists, city.Specialists) {
			return false
		}
		seen[city.ID] = true
		total := 0
		for kind, count := range city.Specialists {
			if !supportedSpecialist(kind) || count < 0 || count > city.Population-total {
				return false
			}
			total += count
		}
		for _, n := range []int{city.ProducedFood, city.NetFood, city.GrossProduction, city.NetProduction, city.GrossGold, city.NetGold, city.WagesNeeded, city.BuildingUpkeep, city.Happiness} {
			if int64(n) < -(1<<53) || int64(n) > 1<<53 {
				return false
			}
		}
	}
	return true
}
