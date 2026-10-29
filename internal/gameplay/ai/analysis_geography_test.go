package ai

import (
	"context"
	"errors"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func observedGeographyFixture() visibility.Projection {
	return visibility.Projection{ViewerPlayerID: "own", World: &visibility.WorldProjection{MinX: -1, Width: 3, Height: 1, WrapX: false}, Rules: &visibility.RulesProjection{Movement: &rules.RuntimeMovement{Configured: true, Terrains: []rules.RuntimeTerrain{{ID: "land", Domains: []string{"land", "air"}}, {ID: "water", Domains: []string{"sea", "air"}}, {ID: "ambiguous", Domains: []string{"land", "sea"}}}}}, Tiles: []visibility.TileProjection{{ID: "west", X: -1, Terrain: "land"}, {ID: "middle", X: 0, Terrain: "water"}, {ID: "east", X: 1, Terrain: "land"}}}
}
func TestObserveAnalysisGeographyUsesProjectedTerrainAndPreservesFog(t *testing.T) {
	// Source World::GrowLand/GrowWater; AI-001 excludes hidden global continents.
	// The producer gets only public geometry, known terrain and public domains.
	input := observedGeographyFixture()
	snapshot, err := ObserveAnalysisGeography(context.Background(), input, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Cells) != 3 || len(snapshot.UnclassifiedTileIDs) != 0 || snapshot.Cells[0].X != 0 || snapshot.Cells[2].X != 2 {
		t.Fatalf("geography snapshot=%+v", snapshot)
	}
	geo, err := retail.NewObservedGeography(context.Background(), snapshot.Grid, snapshot.Cells)
	if err != nil {
		t.Fatal(err)
	}
	if shared, known := geo.ShareLand([][2]int{{0, 0}}, [][2]int{{2, 0}}); shared || !known {
		t.Fatal("known water separation not retained")
	}
	input.Tiles[1].Stale = true
	input.Tiles[1].Terrain = "land"
	snapshot, err = ObserveAnalysisGeography(context.Background(), input, 1)
	if err != nil {
		t.Fatal(err)
	}
	geo, err = retail.NewObservedGeography(context.Background(), snapshot.Grid, snapshot.Cells)
	if err != nil {
		t.Fatal(err)
	}
	if shared, known := geo.ShareLand([][2]int{{0, 0}}, [][2]int{{2, 0}}); shared || known {
		t.Fatal("last-seen land filled a current unknown bridge")
	}
}
func TestObserveAnalysisGeographyMissingOrAmbiguousTerrainStaysUnknown(t *testing.T) {
	for _, terrain := range []string{"absent", "ambiguous"} {
		input := observedGeographyFixture()
		input.Tiles[1].Terrain = terrain
		snapshot, err := ObserveAnalysisGeography(context.Background(), input, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(snapshot.Cells) != 2 || len(snapshot.UnclassifiedTileIDs) != 1 || snapshot.UnclassifiedTileIDs[0] != "middle" {
			t.Fatalf("missing terrain invented: %+v", snapshot)
		}
		geo, err := retail.NewObservedGeography(context.Background(), snapshot.Grid, snapshot.Cells)
		if err != nil {
			t.Fatal(err)
		}
		if _, known := geo.ShareLand([][2]int{{0, 0}}, [][2]int{{2, 0}}); known {
			t.Fatal("unknown geography became known false")
		}
	}
}
func TestObserveAnalysisGeographyRejectsMalformedProjectionAndCancels(t *testing.T) {
	for _, change := range []func(*visibility.Projection){func(p *visibility.Projection) { p.Rules = nil }, func(p *visibility.Projection) { p.Rules.Movement = nil }, func(p *visibility.Projection) { p.Tiles[0].X = 100 }, func(p *visibility.Projection) { p.Tiles = append(p.Tiles, p.Tiles[0]) }} {
		p := observedGeographyFixture()
		change(&p)
		if _, err := ObserveAnalysisGeography(context.Background(), p, 1); err == nil {
			t.Fatal("invalid known geography accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveAnalysisGeography(ctx, observedGeographyFixture(), 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("geography cancellation=%v", err)
	}
}
