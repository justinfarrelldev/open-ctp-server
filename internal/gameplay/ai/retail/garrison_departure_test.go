package retail

import (
	"context"
	"math"
	"testing"
)

func garrisonInt(value int64) *int64       { return &value }
func garrisonFloat(value float64) *float64 { return &value }
func garrisonBool(value bool) *bool        { return &value }
func garrisonClass(value Class) *Class     { return &value }
func garrisonDepartureFixture() GarrisonDepartureFacts {
	return GarrisonDepartureFacts{CityPresent: garrisonBool(true), GroundMovement: garrisonBool(true), SamePosition: garrisonBool(false), Class: garrisonClass(ClassDefend), Current: GarrisonObservation{State: GarrisonState{Count: 4, Strength: 100}, Known: true}, Needed: GarrisonObservation{State: GarrisonState{Count: 2, Strength: 60}, Known: true}, DefenseCount: garrisonInt(2), DefenseStrength: garrisonInt(30), CityDefenderBonus: garrisonFloat(5)}
}

// CTPGoal::NeededForGarrison/FollowPathToTask; AI-042 excludes unset output
// references and writes. Source remaining4-2 /100-(30+5*2) =2/60, both >= gates.
func TestGarrisonDepartureRequiresBothNativeCountAndStrengthAndOnlyThenPreparesUpdate(t *testing.T) {
	facts := garrisonDepartureFixture()
	result, err := AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || result.Required.Value || result.Update == nil || result.Update.State != (GarrisonState{Count: 2, Strength: 60}) {
		t.Fatalf("native departure reservation=%+v %v", result, err)
	}
	facts.Needed.State.Count = 3
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || !result.Required.Value || result.Update != nil {
		t.Fatal("insufficient remaining count allowed departure/cache mutation")
	}
	facts.Needed.State.Count = 2
	facts.Needed.State.Strength = 61
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || !result.Required.Value || result.Update != nil {
		t.Fatal("insufficient remaining strength allowed departure/cache mutation")
	}
}
func TestGarrisonDepartureIrrelevantBranchesNeverInventCacheOutputs(t *testing.T) {
	for _, facts := range []GarrisonDepartureFacts{{CityPresent: garrisonBool(false)}, {GroundMovement: garrisonBool(false)}, {SamePosition: garrisonBool(true)}, {Class: garrisonClass(ClassSpecial | ClassDefend)}, {Class: garrisonClass(ClassTransport | ClassDefend)}, {Class: garrisonClass(0)}} {
		result, err := AssessGarrisonDeparture(context.Background(), facts)
		if err != nil || !result.Required.Known || result.Required.Value || result.Update != nil {
			t.Fatal("air/sea/no-city/same-position/ineligible branch emitted uninitialized or unnecessary city cache data")
		}
	}
}
func TestGarrisonDeparturePreservesUnknownAndEstimateDependencies(t *testing.T) {
	facts := garrisonDepartureFixture()
	facts.Current.Known = false
	result, err := AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || result.Required.Known || result.Update != nil {
		t.Fatal("missing current city state became zero/full garrison")
	}
	facts = garrisonDepartureFixture()
	facts.CityPresent = nil
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || result.Required.Value || result.Update != nil {
		t.Fatal("independently sufficient remainder did not agree across unknown irrelevant/relevant city branches")
	}
	facts.Needed.State.Count = 3
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || result.Required.Known || result.Update != nil {
		t.Fatal("unknown city relevance became required garrison")
	}
	facts = garrisonDepartureFixture()
	facts.Needed.Estimated = true
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || result.Required.Value || !result.Required.Estimated || result.Update == nil || result.Update.Estimated {
		t.Fatal("needed threat estimate was lost or contaminated the independent own remaining cache")
	}
}
func TestGarrisonDepartureUsesCheckedWideCountsAndProducts(t *testing.T) {
	facts := garrisonDepartureFixture()
	facts.Current.State.Count = 200
	facts.DefenseCount = garrisonInt(130)
	facts.DefenseStrength = garrisonInt(0)
	facts.CityDefenderBonus = garrisonFloat(0)
	result, err := AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || result.Update == nil || result.Update.State.Count != 70 {
		t.Fatal("source sint8 current/subtraction narrowed valid wide own counts")
	}
	facts.DefenseCount = garrisonInt(math.MaxInt32)
	facts.CityDefenderBonus = garrisonFloat(math.MaxInt32)
	if _, err := AssessGarrisonDeparture(context.Background(), facts); err == nil {
		t.Fatal("unsafe city-defense product converted to imprecise/unbounded strength")
	}
	facts = garrisonDepartureFixture()
	facts.Current.State.Count = 0
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || !result.Required.Value || result.Update != nil {
		t.Fatal("negative remaining count wrapped into a valid departure")
	}
}
