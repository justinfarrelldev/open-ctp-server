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
	state.Cities[0].NativeEconomy = &NativeCityEconomyState{Vision: &NativeUnitVision{Version: nativeUnitVisionVersion}}
	if !nativeObservedFoundingSite(state, seen, "own", state.Tiles[2]) {
		t.Fatal("undetected foreign center blocked settlement")
	}
	// A garrison or hut approach is not founding: spacing cannot reject it.
	if step, known, err := nativeSourceObservedGoalRoute(context.Background(), route(seen), state.Tiles[2]); err != nil || !known || step.ID != "step" {
		t.Fatalf("non-settlement route near city: %q, %v, %v", step.ID, known, err)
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

func TestNativeSettlementTaskRechecksAfterApproach(t *testing.T) {
	state := nativeSingletonFoundingFixture(t, ControllerAI, "sequential")
	r := mustNativeBirthRuntime(t, state)
	fresh := true
	unit := &state.Units[0]
	unit.FirstMove = &fresh
	unit.NativeMovement = &NativeUnitMovement{Version: NativeUnitMovementVersion, Current: 100}
	unit.TypeID = "SETTLER"
	unit.Domain = DomainLand
	unit.MaxMovement, unit.Movement = 100, 100
	r.Units = []rules.RuntimeUnitDefinition{{ID: "SETTLER", Domain: DomainLand, Movement: 100, NativeSettlement: &rules.RuntimeNativeUnitSettlement{Land: true}}}
	r.Movement = rules.RuntimeMovement{Configured: true, OpenAccess: true, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Domains: []string{DomainLand}, Cost: 1}}}
	state.Tiles = []Tile{{ID: "t0", Terrain: TerrainPlains}, {ID: "site", X: 1, Terrain: TerrainPlains}}
	state.Cities = nil
	state.Overlays = []TileOverlay{{ID: "watch", TileID: "site", OwnerID: unit.OwnerID, Kind: "improvement", VisionRange: 2}}
	army := state.Armies[0]
	army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
	goal := NativeSourceGoal{TypeID: "LAND", Sequence: 3, X: 1, Evaluation: &NativeSourceGoalEvaluation{Settlement: &NativeSourceSettlementEvaluation{Facts: NativeSourcePriorityFacts{Settlement: true}}}}
	task := func() (*NativeSourceMatchingTask, error) {
		return nativeSourceSettlementTask(context.Background(), state, unit.OwnerID, goal, army, "task", r)
	}
	move, err := task()
	if err != nil || move.OrderID != "ORDER_MOVE" || move.NextTileID != "site" || !move.ApproachSettlement {
		t.Fatalf("approach %+v %v", move, err)
	}
	// Garrison and rally approaches share the observed one-step planner. A
	// foreign city absent from detection must not change its choice.
	r.Movement.RetailMovementVersion = 1
	state.Cities = []City{{ID: "undetected", OwnerID: "foreign", TileID: "site", NativeEconomy: &NativeCityEconomyState{}}}
	step, ok, err := nativeSourceObservedArmyApproach(context.Background(), state, army, *unit, state.Tiles[1], r)
	if err != nil || !ok || step.ID != "site" {
		t.Fatal("hidden city vetoed observer approach", step.ID, ok, err)
	}
	state.Cities = nil
	r.Movement.RetailMovementVersion = 0
	unit.TileID = "site"
	found, err := task()
	if err != nil || found.OrderID != "ORDER_SETTLE" || found.CityName == "" || found.GoalID != move.GoalID {
		t.Fatalf("founding %+v %v", found, err)
	}
	state.Tiles[1].InfluenceCityID = "now-occupied"
	if got, err := nativeSourceSettlementOffer(context.Background(), state, unit.OwnerID, goal, army, "task", r); err != nil || got != nil {
		t.Fatalf("observed occupied site did not release: %+v %v", got, err)
	}
	if got, err := task(); got != nil || err == nil {
		t.Fatalf("stale founding proposal %+v %v", got, err)
	}
	state.Tiles[1].InfluenceCityID = ""
	state.Units = append(state.Units, Unit{ID: "visitor", OwnerID: "peer", TileID: "site"})
	if got, err := task(); got != nil || err == nil {
		t.Fatalf("visible foreign occupation allowed founding: %+v %v", got, err)
	}
	state.Units[1].Effects = []Effect{{Kind: EffectStealth}}
	if got, err := task(); err != nil || got.OrderID != "ORDER_SETTLE" {
		t.Fatalf("hidden occupant altered settlement choice: %+v %v", got, err)
	}
}
