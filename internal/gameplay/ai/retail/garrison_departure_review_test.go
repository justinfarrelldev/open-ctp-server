package retail

import (
	"context"
	"math"
	"testing"
)

func TestGarrisonDepartureAdmissionCancellationAndUpdateOwnership(t *testing.T) {
	facts := garrisonDepartureFixture()
	result, err := AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || result.Update == nil {
		t.Fatal(err)
	}
	result.Update.State.Count = 999
	if facts.Current.State.Count != 4 {
		t.Fatal("proposal mutated current own cache observation")
	}
	if _, err := AssessGarrisonDeparture(nil, facts); err == nil {
		t.Fatal("nil source departure context accepted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := AssessGarrisonDeparture(cancelled, GarrisonDepartureFacts{GroundMovement: garrisonBool(false)}); err == nil || result.Required.Known || result.Update != nil {
		t.Fatal("canceled non-ground exemption returned known cache work")
	}
	for _, bad := range []func(*GarrisonDepartureFacts){func(f *GarrisonDepartureFacts) { f.Current.State.Count = -1 }, func(f *GarrisonDepartureFacts) { f.Needed.State.Strength = math.NaN() }, func(f *GarrisonDepartureFacts) { f.CityDefenderBonus = garrisonFloat(math.Inf(1)) }, func(f *GarrisonDepartureFacts) { f.Class = garrisonClass(Class(1 << 20)) }, func(f *GarrisonDepartureFacts) { f.DefenseCount = garrisonInt(-1) }} {
		input := garrisonDepartureFixture()
		bad(&input)
		if _, err := AssessGarrisonDeparture(context.Background(), input); err == nil {
			t.Fatal("invalid native garrison data was narrowed/defaulted")
		}
	}
}
func TestGarrisonDepartureDoesNotUseUnknownNonExemptFieldsAsFalse(t *testing.T) {
	facts := garrisonDepartureFixture()
	facts.Class = nil
	facts.Needed.State.Count = 3
	result, err := AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || result.Required.Known || result.Update != nil {
		t.Fatal("missing class eligibility became a departing/retained army")
	}
	facts = garrisonDepartureFixture()
	facts.SamePosition = nil
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || result.Required.Value || result.Update != nil {
		t.Fatal("same/other position agreement failed or produced an unproven departure cache update")
	}
	facts.Needed.State.Strength = 61
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || result.Required.Known || result.Update != nil {
		t.Fatal("unknown same-position branch was assumed a real departure")
	}
}
