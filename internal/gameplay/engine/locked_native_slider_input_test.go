package engine

import "testing"

func TestLockedNativeSliderQuoteRequiresExactOwnerCensus(t *testing.T) {
	request := OwnEconomicForecastRequest{PlayerID: "actor", Social: &EconomicSocialSettings{}}
	current := map[string]lockedSliderCity{"city": {population: 3, specialists: map[string]int{"POP_FARMER": 1}}}
	fixture := func() *OwnEconomicForecast {
		return &OwnEconomicForecast{Request: request, Cities: []OwnEconomicCityForecast{{ID: "city", Population: 3, Specialists: map[string]int{"POP_FARMER": 1}}}}
	}
	if !lockedNativeSliderQuoteMatches(request, fixture(), current) {
		t.Fatal("exact own observation declined")
	}
	for _, mutate := range []func(*OwnEconomicForecast){
		func(q *OwnEconomicForecast) { q.Request.PlayerID = "foreign" },
		func(q *OwnEconomicForecast) { q.Cities[0].ID = "foreign-city" },
		func(q *OwnEconomicForecast) { q.Cities[0].Population++ },
		func(q *OwnEconomicForecast) { q.Cities[0].Specialists["POP_FARMER"]++ },
		func(q *OwnEconomicForecast) { q.Cities = nil },
	} {
		q := fixture()
		mutate(q)
		if lockedNativeSliderQuoteMatches(request, q, current) {
			t.Fatalf("accepted changed quote: %+v", q)
		}
	}
}
