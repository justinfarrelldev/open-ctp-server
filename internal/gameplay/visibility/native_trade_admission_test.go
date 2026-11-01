package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

// A source pool marker cannot justify advertising the still-unimplemented
// source route body through the old scalar/straight-line action adapter.
func TestNativeTradePoolSuppressesLegacyRouteAdvertisement(t *testing.T) {
	state := fixtureState()
	state.Players = []engine.Player{{ID: "a", NationID: "na", Lifecycle: engine.PlayerActive, Controller: engine.ControllerHuman}}
	state.Phase.ActivePlayerOrder = []string{"a"}
	state.Nations = []engine.Nation{{ID: "na"}}
	state.TradeRoutes = nil
	projection := Projection{Cities: []CityProjection{{ID: "source", OwnerID: "a"}, {ID: "destination", OwnerID: "a"}}}
	if actions := tradeRouteActions(state, projection, "a"); len(actions) == 0 {
		t.Fatal("legacy route fixture is not eligible")
	}
	state.NativeTradeRoutes = &engine.NativeTradeRouteState{}
	if actions := tradeRouteActions(state, projection, "a"); len(actions) != 0 {
		t.Fatal("native pool borrowed legacy route advertisement", actions)
	}
}
