package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestSourceMapOwnPiracyLossRequiresVisibleOutgoingCohort(t *testing.T) {
	state := State{Cities: []City{{ID: "a", OwnerID: "own", TileID: "a"}, {ID: "b", OwnerID: "peer", TileID: "b"}}, TradeRoutes: []TradeRoute{{ID: "r", SourceCityID: "a", DestinationCityID: "b", Gold: 12, PiratingArmyID: "pirate", Native: &NativeResourceRoute{Version: rules.NativeTradeLifecycleVersion, OwnerID: "own"}}}, Units: []Unit{{ID: "detected", ArmyID: "pirate", OwnerID: "peer", TileID: "b"}}}
	own := map[string]string{"r": "a"}
	visible := map[string]bool{"a": true, "b": true}
	amount, err := observedOutgoingPiracyLoss(state, "own", own, visible)
	if err != nil || amount == nil || *amount != 12 {
		t.Fatal(amount, err)
	}
	delete(visible, "b")
	amount, err = observedOutgoingPiracyLoss(state, "own", own, visible)
	if err != nil || amount != nil {
		t.Fatal("hidden endpoint supplied a loss")
	}
	visible["b"] = true
	state.Units = nil
	amount, err = observedOutgoingPiracyLoss(state, "own", own, visible)
	if err != nil || amount != nil {
		t.Fatal("missing pirate became known")
	}
	state.TradeRoutes[0].PiratingArmyID = ""
	amount, err = observedOutgoingPiracyLoss(state, "own", own, visible)
	if err != nil || amount != nil {
		t.Fatal("an empty canonical pirate ID disclosed more than an undetected pirate")
	}
}
