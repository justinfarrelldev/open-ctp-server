package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestPreparedRoutingMatchesFrozenOriginalChoices(t *testing.T) {
	for _, shape := range []string{topology.Flat, topology.Earth, topology.Donut} {
		for _, ai := range []bool{false, true} {
			t.Run(fmt.Sprint(shape, "/", ai), func(t *testing.T) {
				for seed := 0; seed < 128; seed++ {
					state := playerGeometryMovementState(t)
					state.Tiles = state.Tiles[:81]
					grid, _ := topology.New(shape, 9, 9)
					state.Topology = &grid
					if ai {
						state.Players[0].Controller = ControllerAI
					}
					for n := range state.Tiles {
						if (n+seed*7)%13 == 0 {
							state.Tiles[n].Terrain = TerrainForest
						}
					}
					if seed%5 == 0 {
						state.Units[0].VisibilityRange = 2
					}
					if seed%7 == 0 {
						state.Units = append(state.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: fmt.Sprintf("%d,%d", seed%9, (seed*3)%9), Domain: DomainLand, ZOC: true})
					}
					if seed%11 == 0 {
						state.Units[0].MaxFuel = 3
						state.Units[0].Fuel = 1
					}
					if seed%17 == 0 {
						state.Cities = []City{{ID: "foreign", OwnerID: "player-b", TileID: "6,6", Population: 1}}
					}
					order := MovementOrder{PlayerID: "player-a", UnitID: "traveller", UnitIDs: []string{"traveller"}, TileID: "4,4", TargetX: seed % 9, TargetY: (seed*5 + 1) % 9}
					runtime, err := runtimeRulesForState(state)
					if err != nil {
						t.Fatal(err)
					}
					got, found := nextMovementStep(state, order, runtime)
					want, expected := frozenOriginalNextMovementStep(state, order, runtime)
					if found != expected || found && got.ID != want.ID {
						t.Fatalf("source-independent choice differs seed=%d got=%s/%v want=%s/%v", seed, got.ID, found, want.ID, expected)
					}
				}
			})
		}
	}
}

func TestRoutePreparationDoesNotChangePeacefulCityAccessPolicy(t *testing.T) {
	state := playerGeometryMovementState(t)
	state.Cities = []City{{ID: "foreign", OwnerID: "player-b", TileID: "5,4", Population: 1}}
	runtime, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	tile, _ := tileByID(state, "5,4")
	if CanAccessMovementTerrain(state, runtime, "player-a", tile) {
		t.Fatal("performance closure changed prior-war city restriction")
	}
}
