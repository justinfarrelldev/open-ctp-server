package engine

import (
	"context"
	"testing"
)

// CityData::GrowOrStarve1592: a negative rate with exhausted protection first
// subtracts10000, queues ONE loss, then adds10000. Negative debt survives.
func TestNativePipelineSignedStarvationDebtProtectionAndCityDeath(t *testing.T) {
	state, runtime := nativePipelineState(t)
	for n := range runtime.Movement.Terrains {
		if runtime.Movement.Terrains[n].ID == "TERRAIN_PLAINS" {
			runtime.Movement.Terrains[n].Food = 0
		}
	}
	repinNativePipeline(t, &state, runtime)
	state.Cities[0].StarvationTurns = 0
	inspector, _ := NewNativeEconomicInspector(state)
	result, err := inspector.City(context.Background(), "home", "player-a", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// population3, nonslaves2=>foodDelta-24. SizeONE popScale(3-1)/(6-1)=.4,
	// rate=75-.4*(75-2500)=1045; trunc(-24/250*1045)=-100.
	if result.GrowthRate != -100 {
		t.Fatalf("literal native starvation rate: %+v", result)
	}
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	if state.Cities[0].Population != 2 || state.Cities[0].NativeEconomy.PartialPopulation != -100 {
		t.Fatalf("signed source debt was borrowed positive: %+v", state.Cities[0])
	}
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	state, err = DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	state.Phase.Turn++
	if err := advancePeaceMovement(&state, runtime); err != nil {
		t.Fatal(err)
	}
	state.Cities[0].StarvationTurns = 1
	before := state.Cities[0].NativeEconomy.PartialPopulation
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	if state.Cities[0].StarvationTurns != 0 || state.Cities[0].Population != 2 || state.Cities[0].NativeEconomy.PartialPopulation != before {
		t.Fatal("protected source year consumed population debt")
	}
	state.Phase.Turn++
	if err := advancePeaceMovement(&state, runtime); err != nil {
		t.Fatal(err)
	}
	state.Cities[0].Population = 1
	state.Cities[0].Specialists = nil
	if err := advanceNativeCityEconomy(&state, &state.Cities[0], runtime); err != nil {
		t.Fatal(err)
	}
	if len(state.Cities) != 0 {
		t.Fatal("actual final source population loss did not remove city")
	}
}

func TestNativePipelineFreshStarvationProtectionUsesSourceConstant(t *testing.T) {
	state, _ := nativePipelineState(t)
	if state.Cities[0].StarvationTurns != 3 {
		t.Fatalf("source BASE_STARVATION_PROTECTION3 not initialized: %+v", state.Cities[0])
	}
}
