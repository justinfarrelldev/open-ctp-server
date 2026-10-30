package ai

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

// WrldCont::GrowWater -> ResetCanalsTunnels -> GrowLand -> restore tunnels.
// Seed/RNG none, turn76, no memory. Land-port joins oceans, sea tunnel joins
// lands but remains WATER in final query and does not inflate land size.
func TestStrategicNativeGeographyPortAndTunnelChronology(t *testing.T) {
	p := visibility.Projection{ViewerPlayerID: "own", Turn: 76, World: &visibility.WorldProjection{Width: 3, Height: 1}, Rules: &visibility.RulesProjection{NativeConnectivity: &rules.RuntimeNativeConnectivity{Version: rules.OriginalNativeConnectivityVersion}}}
	mk := func(id string, x int, mask rules.NativeMovementMask, tunnel bool) visibility.TileProjection {
		return visibility.TileProjection{ID: id, X: x, Observed: 76, NativeConnectivity: &rules.NativeConnectivityCell{Version: rules.OriginalNativeConnectivityVersion, Movement: mask, CanalTunnel: tunnel}}
	}
	p.Tiles = []visibility.TileProjection{mk("a", 0, rules.NativeMoveSea, false), mk("p", 1, rules.NativeMoveLand, false), mk("b", 2, rules.NativeMoveShallowWater, false)}
	p.Cities = []visibility.CityProjection{{ID: "port", OwnerID: "own", TileID: "p", Observed: 76, Population: 1}}
	g, err := ObserveStrategicGeography(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	a, ak := g.Continent(0, 0)
	b, bk := g.Continent(2, 0)
	if !ak || !bk || a.Land || b.Land || a.ID != b.ID || a.Size != 2 || !a.Complete {
		t.Fatalf("port did not join water without counting as water %+v %+v", a, b)
	}
	p.Tiles = []visibility.TileProjection{mk("a", 0, rules.NativeMoveLand, false), mk("t", 1, rules.NativeMoveSea|rules.NativeMoveLand, true), mk("b", 2, rules.NativeMoveLand, false)}
	p.Cities = nil
	g, err = ObserveStrategicGeography(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	a, _ = g.Continent(0, 0)
	b, _ = g.Continent(2, 0)
	tunnel, _ := g.Continent(1, 0)
	if !a.Land || a.ID != b.ID || a.Size != 2 || !a.Complete || tunnel.Land || tunnel.Size != 1 {
		t.Fatalf("tunnel restore/size %+v %+v %+v", a, b, tunnel)
	}
	p.Tiles[1].Stale = true
	g, err = ObserveStrategicGeography(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	a, _ = g.Continent(0, 0)
	b, _ = g.Continent(2, 0)
	if a.ID == b.ID || a.Complete || b.Complete {
		t.Fatal("stale bridge certified connection/separation")
	}
}
