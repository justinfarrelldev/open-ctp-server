package visibility

import (
	"context"
	"testing"
)

func TestRoutePreviewUnknownTargetReturnsOnlyReachableKnownPrefix(t *testing.T) {
	p := routePreviewProjection()
	known := p.Tiles[:0]
	for _, tile := range p.Tiles {
		if tile.X <= 2 {
			known = append(known, tile)
		}
	}
	p.Tiles = known
	result, err := PreviewMovementRoute(context.Background(), p, RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash})
	if err != nil || result == nil || result.Status != "partial" || len(result.Legs) != 2 {
		t.Fatal("known prefix toward unexplored target withheld/invented", result, err)
	}
	for n, leg := range result.Legs {
		if leg.X > 2 || leg.TileID == "2,1" || leg.OwnerTurnOffset != n {
			t.Fatal("prefix crossed unknown/water or wrong budget", leg)
		}
	}
	last := result.Legs[len(result.Legs)-1]
	if last.X != 2 {
		t.Fatal("prefix did not reach observed frontier", last)
	}
}
