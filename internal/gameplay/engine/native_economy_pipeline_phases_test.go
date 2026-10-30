package engine

import "testing"

// Player::BeginTurnAllCities first-pass happiness/crime precedes ALL resource
// collection/production. City callbacks must not use last year's crime here.
func TestNativePipelineActualYearFirstPassCrimePrecedesProduction(t *testing.T) {
	state, _ := nativePipelineState(t)
	next, err := RecalculateRound(state)
	if err != nil {
		t.Fatal(err)
	}
	if next.Cities[0].NativeEconomy.GrossProduction != 12 || next.Cities[0].NativeEconomy.NetProduction != 10 {
		t.Fatalf("source firstpass happiness75=>crime.10 BEFORE12-ceil1.2=10: %+v", next.Cities[0].NativeEconomy)
	}
}
