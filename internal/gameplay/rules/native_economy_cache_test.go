package rules

import (
	"reflect"
	"testing"
)

func TestNativeEconomyClosedMapsOwnNestedValuesAndPreserveNilEmpty(t *testing.T) {
	original := map[string][]*NativeEconomyGovernment{"g": {{ID: "g", Values: map[string]float64{"FoodCoef": 1}}}}
	copied := cloneRulesValue(reflect.ValueOf(original)).Interface().(map[string][]*NativeEconomyGovernment)
	copied["g"][0].Values["FoodCoef"] = 9
	if original["g"][0].Values["FoodCoef"] != 1 {
		t.Fatal("nested native government map aliases source")
	}
	var missing map[string]float64
	if !cloneRulesValue(reflect.ValueOf(missing)).IsNil() {
		t.Fatal("nil map became known empty")
	}
	empty := map[string]float64{}
	if cloneRulesValue(reflect.ValueOf(empty)).IsNil() {
		t.Fatal("known empty map became missing")
	}
	for _, unsupported := range []any{map[int]float64{1: 1}, map[string]any{"not-closed": []int{1}}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("unsupported closed rules map shape silently copied")
				}
			}()
			cloneRulesValue(reflect.ValueOf(unsupported))
		}()
	}
}
