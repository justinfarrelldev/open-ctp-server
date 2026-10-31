package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestDestroyNativeCityActualDeathDestroysCityWondersPreservesPaidIncomeAndPhysicalHistory(t *testing.T) {
	state, runtime := nativeWorldHistoryState(t)
	if err := AdvanceNativeEconomyPlayerYear(context.Background(), &state, "player-a"); err != nil {
		t.Fatal(err)
	}
	city := state.Cities[0]
	asset := runtime.NativeEconomy.Wonders[0]
	state.Wonders = []Wonder{{ID: asset.ID, OwnerID: city.OwnerID, CityID: city.ID}}
	income := *state.Nations[0].NativeEconomy.Income
	income.CityIDs = append([]string{}, income.CityIDs...)
	gold := state.Nations[0].Gold
	maxCities := state.Nations[0].MaxCityCount
	if err := DestroyNativeCity(context.Background(), &state, city.ID); err != nil {
		t.Fatal(err)
	}
	if len(state.Cities) != 0 || !state.Wonders[0].Destroyed {
		t.Fatal("actualcitydeath keptcity/wonderactive")
	}
	if state.Nations[0].Gold != gold || state.Nations[0].MaxCityCount != maxCities || !reflect.DeepEqual(*state.Nations[0].NativeEconomy.Income, income) {
		t.Fatal("citydeath rewrote actualpaidincome or historicalmax")
	}
	ids, err := SourceActorCityRoster(state, "player-a")
	if err != nil || ids == nil || len(ids) != 0 {
		t.Fatal("actualstablecitydeletion", ids, err)
	}
}

func TestDestroyNativeCityUnavailableOrCancelledPreflightPublishesNothing(t *testing.T) {
	for _, kind := range []string{"cancel", "missing-city-order", "touching-route", "unknown-city"} {
		t.Run(kind, func(t *testing.T) {
			state, _ := nativeWorldHistoryState(t)
			id := state.Cities[0].ID
			ctx := context.Background()
			switch kind {
			case "cancel":
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			case "missing-city-order":
				state.Nations[0].NativeEconomy.CityOrder = nil
			case "touching-route":
				state.TradeRoutes = []TradeRoute{{ID: "route", SourceCityID: id, DestinationCityID: "unknown"}}
			case "unknown-city":
				id = "absent"
			}
			before, _ := CanonicalStateJSON(state)
			if err := DestroyNativeCity(ctx, &state, id); err == nil {
				t.Fatal("unavailabledeathpublished", kind)
			}
			after, _ := CanonicalStateJSON(state)
			if string(before) != string(after) {
				t.Fatal("preflight changedcanonicalstate", kind)
			}
		})
	}
}
