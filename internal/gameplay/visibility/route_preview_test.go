package visibility

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func routePreviewProjection() Projection {
	fresh := true
	p := Projection{ViewerPlayerID: "own", Revision: 12, Turn: 3, Rules: &RulesProjection{ContentHash: strings.Repeat("a", 64), Movement: &rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1}}, World: &WorldProjection{Width: 5, Height: 3}, Units: []UnitProjection{{ID: "warrior", OwnerID: "own", TileID: "0,1", Domain: engine.DomainLand, Movement: 100, MaxMovement: 100, FirstMove: &fresh}}}
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			domains := []string{engine.DomainLand}
			if x == 2 && y == 1 {
				domains = []string{engine.DomainSea}
			}
			p.Tiles = append(p.Tiles, TileProjection{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Planning: &TilePlanning{Cost: 100, Domains: domains, Accessible: true}})
		}
	}
	return p
}
func TestAuthoritativeRoutePreviewReturnsDetourLegsAndOwnerTurnIndicators(t *testing.T) {
	p := routePreviewProjection()
	before := mustProjectionJSON(t, p)
	q := RoutePreviewRequest{UnitID: "warrior", TargetX: 4, TargetY: 1, ExpectedRevision: p.Revision, ContentHash: p.Rules.ContentHash}
	result, err := PreviewMovementRoute(context.Background(), p, q)
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.Status != "complete" || len(result.Legs) != 4 {
		t.Fatal("known legal detour withheld actual legs", result)
	}
	if result.Version != UnitRoutePreviewVersion || result.PlayerID != "own" || result.UnitID != "warrior" || result.Revision != 12 || result.ContentHash != q.ContentHash || result.Turn != 3 || result.OriginTileID != "0,1" || result.TargetX != 4 || result.TargetY != 1 || !reflect.DeepEqual(result.MemberIDs, []string{"warrior"}) {
		t.Fatal("route observation lost exact binding", result)
	}
	x, y := 0, 1
	for n, leg := range result.Legs {
		if leg.TileID == "2,1" || abs(leg.X-x) > 1 || abs(leg.Y-y) > 1 || leg.OwnerTurnOffset != n {
			t.Fatal("illegal geometry/budget/firstmove indicator", n, leg)
		}
		x, y = leg.X, leg.Y
	}
	if x != 4 || y != 1 {
		t.Fatal("route did not reach requested destination")
	}
	if !reflect.DeepEqual(before, mustProjectionJSON(t, p)) {
		t.Fatal("read-only preview changed snapshot")
	}
}
