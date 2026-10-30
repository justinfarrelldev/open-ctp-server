package engine

import (
	"context"
	"testing"
)

// Governor::TestSliderSettings consumes OWN city fields/current treasury only.
// Source-safe budget normalization adds already-debited wages/upkeep back to net
// trade so the AI-015 assessment kernel subtracts them exactly once.
func TestNativePipelineSourceOwnMonetaryCertificateNotEndYearTreasury(t *testing.T) {
	state, _ := nativePipelineState(t)
	inspector, err := NewInspector(state)
	if err != nil {
		t.Fatal(err)
	}
	request := OwnEconomicForecastRequest{Version: NativeEconomicForecastVersion, PlayerID: "player-a", Revision: state.Revision, Turn: state.Phase.Turn, RulesHash: state.Rules.ContentHash}
	quote, err := inspector.OwnNativeEconomicForecast(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	money := quote.SourceSliderMoney
	if money == nil || money.Version != NativeSourceSliderMoneyVersion || money.Treasury != 100 || len(money.Cities) != 1 || money.Cities[0].NetGoldBeforeExplicitCosts != 24 || money.Cities[0].Wages != 8 || money.Cities[0].Upkeep != 0 || money.Cities[0].GrossGold != 40 {
		t.Fatalf("source-own money literals/not postwage doublecharge: %+v", money)
	}
	if quote.CashAvailable {
		t.Fatal("source-own slider certificate mislabelled prophetic end-year cash")
	}
}
