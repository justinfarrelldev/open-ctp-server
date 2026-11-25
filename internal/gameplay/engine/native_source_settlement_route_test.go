package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeSettlementRouteRequiresCompleteObservedAffordablePath(t *testing.T) {
	fresh := true
	state := State{
		Tiles:  []Tile{{ID: "home", Terrain: TerrainPlains}, {ID: "step", X: 1, Terrain: TerrainPlains}, {ID: "site", X: 2, Terrain: TerrainPlains}, {ID: "foreign-city-tile", X: 2, Y: 1, Terrain: TerrainPlains}, {ID: "z-detour", X: 1, Y: 1, Terrain: TerrainPlains}},
		Cities: []City{{ID: "foreign-city", OwnerID: "foreign", TileID: "foreign-city-tile"}},
		Units:  []Unit{{ID: "settler", OwnerID: "own", TileID: "home", Domain: DomainLand, Movement: 1, MaxMovement: 1, FirstMove: &fresh}},
	}
	runtime := &rules.RuntimeRules{Movement: rules.RuntimeMovement{Configured: true, OpenAccess: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1}}}}
	route := func(seen map[string]bool) *preparedMovementRoute {
		return &preparedMovementRoute{state: state, known: state, runtime: runtime, visible: seen,
			order:   MovementOrder{PlayerID: "own", UnitID: "settler", TileID: "home", TargetX: 2},
			group:   movementRouteGroup{movers: []*Unit{&state.Units[0]}, domains: []string{DomainLand}, armyMax: 1},
			spatial: prepareMovementSpatialIndex(state, "own", runtime)}
	}
	seen := map[string]bool{"home": true, "step": true, "site": true}
	step, known, err := nativeSourceSettlementRoute(context.Background(), route(seen), state.Tiles[2])
	if err != nil || !known || step.ID != "step" {
		t.Fatalf("observed route: got %q, %v, %v", step.ID, known, err)
	}
	seen["foreign-city-tile"] = true
	if _, known, err := nativeSourceSettlementRoute(context.Background(), route(seen), state.Tiles[2]); err != nil || known {
		t.Fatalf("observed nearby city did not block new settlement: %v, %v", known, err)
	}
	delete(seen, "foreign-city-tile")
	state.Tiles[1].OwnerID, state.Tiles[1].Open = "foreign", true
	seen["z-detour"] = true
	step, known, err = nativeSourceSettlementRoute(context.Background(), route(seen), state.Tiles[2])
	if err != nil || !known || step.ID != "z-detour" {
		t.Fatalf("neutral detour suppressed by a cheaper foreign route: %q, %v, %v", step.ID, known, err)
	}
	delete(seen, "site")
	if _, known, err := nativeSourceSettlementRoute(context.Background(), route(seen), state.Tiles[2]); err != nil || known {
		t.Fatalf("unknown target became a legal frontier path: %v, %v", known, err)
	}
}
