package ai

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestWrappedAIGeometry(t *testing.T) {
	g, _ := topology.New("earth", 8, 6)
	origin := visibility.TileProjection{ID: "a", X: 0, Y: 2}
	target := visibility.TileProjection{ID: "b", X: 7, Y: 2}
	p := visibility.Projection{World: &visibility.WorldProjection{Width: 8, Height: 6, WrapX: true}}
	if !adjacentOnMap(p, origin, target) {
		t.Fatal("AI ignores seam adjacency")
	}
	if got := pursuitCoverage(origin, []visibility.TileProjection{target}, visibility.TileProjection{}, false, nil, &g); got != -1 {
		t.Fatalf("pursuit score %d", got)
	}
}
