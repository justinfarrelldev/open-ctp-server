package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func TestOwnedGarrisonSetupTruncatesEachArmyBeforeCitySumAndDoesNotTreatSleepAsOrders(t *testing.T) {
	input := ownedGarrisonSetupFixture()
	bonus := float64(0.75)
	input.Projection.Cities[0].DefenderBonus = &bonus
	policy := &retail.CityGarrisonPolicy{}
	threats := map[string]retail.GarrisonThreatObservation{"city": {Known: true}}
	grouped, err := ObserveOwnedCityGarrisons(context.Background(), input, policy, threats)
	if err != nil || grouped[0].Current.State.Strength != 17 {
		t.Fatal("native grouped16+.75*2 must truncate17.5 to17")
	}
	for index := range input.Projection.Units {
		input.Projection.Units[index].ArmyID = ""
		input.Projection.Units[index].Asleep = true
	}
	separate, err := ObserveOwnedCityGarrisons(context.Background(), input, policy, threats)
	if err != nil || separate[0].Current.State.Strength != 16 || separate[0].Current.State.Count != 2 {
		t.Fatal("native per-army12.75->12 /4.75->4 lost or completed sleep treated as a queued order")
	}
	if *input.Projection.Cities[0].DefenderBonus != 0.75 {
		t.Fatal("garrison producer mutated owner fact")
	}
	*separate[0].DefenderBonus = 999
	if bonus != 0.75 {
		t.Fatal("caller mutated original owner bonus through output alias")
	}
}
func TestOwnedGarrisonSetupRejectsInvalidSourceFactsRatherThanForeignFallback(t *testing.T) {
	input := ownedGarrisonSetupFixture()
	policy := &retail.CityGarrisonPolicy{}
	if _, err := ObserveOwnedCityGarrisons(context.Background(), input, policy, map[string]retail.GarrisonThreatObservation{"foreign-city": {Known: true}}); err == nil {
		t.Fatal("foreign threat entry admitted as own source intelligence")
	}
	input.Projection.Cities[0].Specialists["POP_SLAVE"] = 11
	if _, err := ObserveOwnedCityGarrisons(context.Background(), input, policy, nil); err == nil {
		t.Fatal("actual slave population exceeded city population")
	}
	input = ownedGarrisonSetupFixture()
	input.Projection.Cities = nil
	bad := &retail.CityGarrisonPolicy{Defensive: -1}
	if _, err := ObserveOwnedCityGarrisons(context.Background(), input, bad, nil); err == nil {
		t.Fatal("invalid active policy hidden behind empty own city list")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if frames, err := ObserveOwnedCityGarrisons(cancelled, input, policy, nil); err == nil || len(frames) != 0 {
		t.Fatal("canceled source city cache returned facts")
	}
}
