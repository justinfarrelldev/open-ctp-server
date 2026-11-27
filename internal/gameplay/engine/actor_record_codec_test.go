package engine

import (
	"math"
	"reflect"
	"testing"
)

func TestActorRecordCollectionCodecStorage(t *testing.T) {
	for _, field := range []string{"Cities", "Nations", "Units", "Armies", "Overlays"} {
		t.Run(field, func(t *testing.T) {
			for n := 0; n < 18; n++ {
				var state State
				v := reflect.ValueOf(&state).Elem().FieldByName(field)
				v.Set(reflect.MakeSlice(v.Type(), n, n))
				cold, err := copyOwnedStateFields(state)
				if err != nil {
					t.Fatal(err)
				}
				var w LockedActorWriter
				for pass := 0; pass < 2; pass++ {
					got, err := w.savepointRecords(state, 0, nil)
					if err != nil {
						t.Fatal(err)
					}
					assertPublishedSliceStorage(t, field, reflect.ValueOf(got).FieldByName(field), reflect.ValueOf(cold).FieldByName(field))
					if !reflect.DeepEqual(got, cold) {
						t.Fatal("codec values changed")
					}
					state = got
				}
			}
		})
	}
}

func TestActorRecordCodecErrorPrecedence(t *testing.T) {
	states := []State{
		{Cities: []City{{NativeEconomy: &NativeCityEconomyState{Happiness: math.NaN()}}}, Nations: []Nation{{ResearchOffers: &NativeResearchOfferCache{}}}},
		{Cities: []City{{NativeEconomy: &NativeCityEconomyState{Happiness: math.NaN()}}}, Wonders: []Wonder{{Effects: []Effect{{NativeTimer: &NativeHappinessTimer{}}}}}},
	}

	for _, s := range states {
		_, want := copyOwnedStateFields(s)
		if want == nil {
			t.Fatal("fixture must fail cold codec")
		}
		var w LockedActorWriter
		_, got := w.savepointRecords(s, 0, nil)
		if got == nil || reflect.TypeOf(got) != reflect.TypeOf(want) || got.Error() != want.Error() {
			t.Fatalf("warm %T %v; cold %T %v", got, got, want, want)
		}
	}
}
