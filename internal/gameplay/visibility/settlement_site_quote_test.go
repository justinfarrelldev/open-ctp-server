package visibility

import (
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"testing"
)

// CitySiteAvailable uses same-cell/adjacent cities and influence, NOT national
// ownership. Unknown neighboring city presence must not become allowed=true.
func TestSettlementSiteQuotesRejectInvalidGeometryBeforeTraversal(t *testing.T) {
	p := Projection{ViewerPlayerID: "own", World: &WorldProjection{WrapX: true}, Tiles: []TileProjection{{ID: "a"}}}
	if _, err := QuoteSettlementSites(context.Background(), p, []string{"a"}); err == nil {
		t.Fatal("invalid wrapped geometry was admitted")
	}
}

func TestSettlementSiteQuotesRequireCurrentClosedNeighborhood(t *testing.T) {
	p := Projection{ViewerPlayerID: "own", Revision: 7, Turn: 3, World: &WorldProjection{Width: 3, Height: 1}}
	empty := ""
	p.Tiles = []TileProjection{{ID: "a", X: 0, Observed: 3, InfluenceCityID: &empty, Terrain: engine.TerrainPlains}, {ID: "b", X: 1, Observed: 3, InfluenceCityID: &empty, Terrain: engine.TerrainPlains}}
	quotes, err := QuoteSettlementSites(context.Background(), p, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if !quotes[0].Known || !quotes[0].Available || quotes[1].Known {
		t.Fatal("unknown neighbor became valid site", quotes)
	}
	p.Cities = []CityProjection{{ID: "city", TileID: "a", OwnerID: "enemy", Observed: 3}}
	quotes, err = QuoteSettlementSites(context.Background(), p, []string{"b"})
	if err != nil || !quotes[0].Known || quotes[0].Available {
		t.Fatal("independently decisive current nearby city demanded irrelevant unknown", quotes, err)
	}
}
