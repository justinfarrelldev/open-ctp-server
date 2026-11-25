package ai

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func observedRouteFixture() visibility.Projection {
	value := 10
	return visibility.Projection{ViewerPlayerID: "own", World: &visibility.WorldProjection{MinX: -2, MinY: -1, Width: 4, Height: 3}, Tiles: []visibility.TileProjection{{ID: "pirate-tile", X: -1, Y: 0}}, Cities: []visibility.CityProjection{{ID: "source", OwnerID: "own"}, {ID: "destination", OwnerID: "enemy"}}, Units: []visibility.UnitProjection{{ID: "seen-pirate", OwnerID: "enemy", ArmyID: "pirate-army", TileID: "pirate-tile"}}, TradeRoutes: []visibility.TradeRouteProjection{{ID: "route", SourceCityID: "source", DestinationCityID: "destination", PiratingArmyID: "pirate-army", Gold: &value}}}
}
func TestObserveAnalysisRoutesUsesOnlyPublicAccountingAndObservedPirates(t *testing.T) {
	// Production viewer DTO contains route amount only when authorized. It has
	// no path; don't query hidden canonical geography to fabricate trade risk.
	input := observedRouteFixture()
	routes, err := ObserveAnalysisRoutes(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 || routes[0].OwnerID != "own" || routes[0].Value == nil || *routes[0].Value != 10 || routes[0].Path != nil || !routes[0].PiracyKnown || routes[0].Pirate == nil || routes[0].Pirate.PlayerID != "enemy" || routes[0].Pirate.X != 1 || routes[0].Pirate.Y != 1 {
		t.Fatalf("route observation=%+v", routes)
	}
	input.Units[0].Health = 1
	input.Units[0].Attack = 999
	other, err := ObserveAnalysisRoutes(context.Background(), input)
	if err != nil || !reflect.DeepEqual(routes, other) {
		t.Fatal("private combat counters affected route facts")
	}
	*input.TradeRoutes[0].Gold = 999
	if *routes[0].Value != 10 {
		t.Fatal("route accounting aliases viewer input")
	}
	input = observedRouteFixture()
	input.Units = nil
	routes, err = ObserveAnalysisRoutes(context.Background(), input)
	if err != nil || routes[0].PiracyKnown || routes[0].Pirate != nil {
		t.Fatalf("hidden pirate location fabricated: %+v %v", routes, err)
	}
	input = observedRouteFixture()
	input.TradeRoutes[0].Gold = nil
	input.TradeRoutes[0].PiratingArmyID = ""
	routes, err = ObserveAnalysisRoutes(context.Background(), input)
	if err != nil || routes[0].Value != nil || !routes[0].PiracyKnown || routes[0].Pirate != nil {
		t.Fatal("unknown value/known absence conflated")
	}
}
func TestObservedRoutesFeedAnalysisWithoutInventingRouteGeography(t *testing.T) {
	input := observedRouteFixture()
	routes, err := ObserveAnalysisRoutes(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	model, err := retail.NewObserverAnalysis(context.Background(), retail.AnalysisObservation{ViewerID: "own", Grid: retail.AnalysisGridConfig{Width: 4, Height: 3, Resolution: 1}, Relations: []retail.AnalysisRelation{{PlayerID: "own", Allied: true, Neutral: true}, {PlayerID: "enemy", Contact: true}}, Routes: routes})
	if err != nil {
		t.Fatal(err)
	}
	stats, ok := model.TradeStats("own")
	if !ok || stats.RiskKnown || !stats.PiracyKnown || stats.PiracyLossTotal != 10 {
		t.Fatalf("producer/core knowledge=%+v", stats)
	}
	if loss, ok := model.PiracyLoss("own", 1, 1); !ok || loss != 10 {
		t.Fatalf("producer/core pirate location=%d %v", loss, ok)
	}
	if _, known := model.TradeAtRisk("own", 1, 1); known {
		t.Fatal("analysis inferred unprovided route path")
	}
}

func TestObserveAnalysisRoutesForeignVisibilityDoesNotGrantPrivateAmount(t *testing.T) {
	// Ordinary visibility grants foreign route existence, not its accounting.
	// Even an erroneously filled future DTO field must not enter the controller.
	input := observedRouteFixture()
	input.Cities[0].OwnerID = "foreign"
	first, err := ObserveAnalysisRoutes(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if first[0].Value != nil {
		t.Fatal("foreign route private gold was consumed")
	}
	*input.TradeRoutes[0].Gold = 999
	second, err := ObserveAnalysisRoutes(context.Background(), input)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatal("foreign private amount changed route observations")
	}
}

func TestObserveAnalysisRoutesRejectsStaleOrContradictoryFacts(t *testing.T) {
	for _, change := range []func(*visibility.Projection){
		func(p *visibility.Projection) { p.Cities[0].Stale = true }, func(p *visibility.Projection) { p.Cities[1].Stale = true }, func(p *visibility.Projection) { p.TradeRoutes[0].SourceCityID = "missing" },
		func(p *visibility.Projection) { p.Units[0].TileID = "missing" }, func(p *visibility.Projection) { p.Tiles[0].X = 100 }, func(p *visibility.Projection) { *p.TradeRoutes[0].Gold = -1 },
		func(p *visibility.Projection) { p.TradeRoutes = append(p.TradeRoutes, p.TradeRoutes[0]) },
		func(p *visibility.Projection) {
			p.Units = append(p.Units, visibility.UnitProjection{ID: "bad", OwnerID: "other", ArmyID: "pirate-army", TileID: "pirate-tile"})
		},
	} {
		p := observedRouteFixture()
		change(&p)
		if _, err := ObserveAnalysisRoutes(context.Background(), p); err == nil {
			t.Fatal("contradictory/stale route facts admitted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ObserveAnalysisRoutes(ctx, observedRouteFixture()); !errors.Is(err, context.Canceled) {
		t.Fatalf("route cancellation=%v", err)
	}
}

func TestObservedParticipantPathFeedsTradeRisk(t *testing.T) {
	p := observedRouteFixture()
	p.Cities[0].TileID = "a"
	p.Cities[1].TileID = "b"
	p.Tiles = append(p.Tiles, visibility.TileProjection{ID: "a", X: -2, Y: -1}, visibility.TileProjection{ID: "b", X: 0, Y: -1})
	p.TradeRoutes[0].PathTileIDs = []string{"a", "pirate-tile", "b"}
	routes, err := ObserveAnalysisRoutes(context.Background(), p)
	if err != nil || routes[0].Path == nil || (*routes[0].Path)[1] != [2]int{1, 1} {
		t.Fatalf("path %+v %v", routes, err)
	}
	p.Cities[0].OwnerID = "other"
	routes, err = ObserveAnalysisRoutes(context.Background(), p)
	if err != nil || routes[0].Path != nil {
		t.Fatal("foreign path admitted", err)
	}
}
