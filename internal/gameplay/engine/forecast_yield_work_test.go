package engine

import (
	"reflect"
	"sync"
	"testing"
)

func TestForecastCurrentYieldIsSharedOwnedAndNotASecondNativePreparation(t *testing.T) {
	for _, native := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "native"}[native], func(t *testing.T) {
			state := task10State()
			if native {
				state, _ = nativeEconomyState(t)
			}
			for n := range state.Cities {
				state.Cities[n].Queue = []ProductionItem{{Kind: ProductionUnit, ID: "display-target", Cost: 12}}
			}
			inspector, err := NewInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			for _, city := range state.Cities {
				forecast := inspector.Production(city.ID, city.OwnerID)
				if forecast == nil || forecast.Rate == nil {
					t.Fatal("actual production display did not calculate a rate", forecast)
				}
				if _, present := inspector.currentYields[city.ID]; !present {
					t.Fatal("production bypassed shared yield")
				}
				want, err := cityYieldWithRuntime(state, city, inspector.runtime)
				if err != nil {
					t.Fatal(err)
				}
				got, err := inspector.currentCityYield(city.ID, city.OwnerID)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatal("yield changed", got, want, err)
				}
				again, err := inspector.currentCityYield(city.ID, city.OwnerID)
				if err != nil || got != again {
					t.Fatal("shared yield changed", again, err)
				}
				if _, err := inspector.currentCityYield(city.ID, "not-the-owner"); err == nil {
					t.Fatal("cached city became foreign authority")
				}
			}
			if len(inspector.currentYields) != len(state.Cities) {
				t.Fatal("one scalar yield per city not retained")
			}
			if native && inspector.nativeEconomy == nil {
				t.Fatal("native yields bypassed inspector's prepared economic root")
			}
			fresh, err := NewInspector(state)
			if err != nil {
				t.Fatal(err)
			}
			var group sync.WaitGroup
			for worker := 0; worker < 8; worker++ {
				group.Add(1)
				go func() {
					defer group.Done()
					for _, city := range state.Cities {
						got := fresh.Production(city.ID, city.OwnerID)
						want := inspector.Production(city.ID, city.OwnerID)
						if !reflect.DeepEqual(got, want) {
							t.Error("concurrent display changed forecast", got, want)
						}
					}
				}()
			}
			group.Wait()
		})
	}
}
