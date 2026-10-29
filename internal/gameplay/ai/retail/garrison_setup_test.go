package retail

import (
	"context"
	"math"
	"testing"
)

func TestNeededCityGarrisonUsesAllThreeCountsSlaveIntegerFloorAndThreatDefenseMatch(t *testing.T) {
	policy := &CityGarrisonPolicy{Offensive: 1, Defensive: 1, Ranged: 1, DefenseMatch: 0.5}
	needed, err := ComputeNeededCityGarrison(context.Background(), policy, 9, GarrisonThreatObservation{Value: 20, Known: true, Estimated: true})
	if err != nil || !needed.Known || !needed.Estimated || needed.State != (GarrisonState{Count: 4, Strength: 10}) {
		t.Fatal("native max(sum3,slaves9/2)*observed threat coefficient changed")
	}
	needed, err = ComputeNeededCityGarrison(context.Background(), policy, 7, GarrisonThreatObservation{Known: true})
	if err != nil || needed.State.Count != 3 || needed.Estimated {
		t.Fatal("native slave division/equality or actual known zero threat lost")
	}
	needed, err = ComputeNeededCityGarrison(context.Background(), policy, 9, GarrisonThreatObservation{})
	if err != nil || needed.Known {
		t.Fatal("missing threat manufactured zero needed defense")
	}
	policy.Ranged = math.MaxInt32
	if _, err := ComputeNeededCityGarrison(context.Background(), policy, 9, GarrisonThreatObservation{Known: true}); err == nil {
		t.Fatal("all three optional garrison getters overflowed minimum count")
	}
}
func TestNativeGarrisonDefenseIsSharedPerArmyCompoundTruncation(t *testing.T) {
	value, err := NativeGarrisonDefense(2, 30, 0.75)
	if err != nil || value != 31 {
		t.Fatal("city cache setup and departure disagree on native31.5->31")
	}
	left, err := NativeGarrisonDefense(1, 0, 0.75)
	if err != nil || left != 0 {
		t.Fatal("per-army fractional source compound assignment did not truncate")
	}
	if 2*left == value {
		t.Fatal("fixture did not distinguish per-army from global bonus truncation")
	}
	if _, err := NativeGarrisonDefense(math.MaxInt32, 0, float64(math.MaxInt32)); err == nil {
		t.Fatal("source wide defense integer guard lost")
	}
}
