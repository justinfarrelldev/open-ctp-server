package visibility

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestTradeRoutePathOnlyCurrentParticipantCorridor(t *testing.T) {
	s := engine.State{Cities: []engine.City{{ID: "a", TileID: "start", OwnerID: "own"}, {ID: "b", TileID: "end", OwnerID: "peer"}}, TradeRoutes: []engine.TradeRoute{{SourceCityID: "a", DestinationCityID: "b", Native: &engine.NativeResourceRoute{Version: rules.NativeTradeLifecycleVersion, OwnerID: "own", Path: []string{"start", "middle", "end"}}}}}
	visible := map[string]bool{"start": true, "end": true, "middle": true}
	p := tradeRouteProjection(s, "own", visible)
	if len(p[0].PathTileIDs) != 3 {
		t.Fatal(p)
	}
	p[0].PathTileIDs[1] = "bad"
	if s.TradeRoutes[0].Native.Path[1] != "middle" {
		t.Fatal("aliased path")
	}
	if tradeRouteProjection(s, "third", visible)[0].PathTileIDs != nil {
		t.Fatal("foreign route path exposed")
	}
	delete(visible, "middle")
	if tradeRouteProjection(s, "own", visible)[0].PathTileIDs != nil {
		t.Fatal("partial path exposed")
	}
}
