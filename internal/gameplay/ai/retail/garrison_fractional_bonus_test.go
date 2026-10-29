package retail

import (
	"context"
	"testing"
)

// CityData::GetDefendersBonus is DOUBLE (building bonus * government defense
// coefficient). NeededForGarrison's sint32 defense_strength += double product
// truncates AFTER adding the base defense, not at each product/bonus lookup.
func TestGarrisonDeparturePreservesFractionalCityBonusCompoundTruncation(t *testing.T) {
	facts := garrisonDepartureFixture()
	bonus := 0.75
	facts.CityDefenderBonus = &bonus
	facts.Needed.State.Strength = 69
	result, err := AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || !result.Required.Known || result.Required.Value || result.Update == nil || result.Update.State.Strength != 69 {
		t.Fatal("30 + .75*2 must truncate31.5 to31 before subtracting current100")
	}
	bonus = -15.25
	facts.Needed.State.Strength = 100
	result, err = AssessGarrisonDeparture(context.Background(), facts)
	if err != nil || result.Update == nil || result.Update.State.Strength != 100 {
		t.Fatal("negative compound result -.5 must truncate toward zero, not subtract floor(-30.5)")
	}
}
