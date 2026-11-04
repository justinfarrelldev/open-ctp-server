package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

func TestUniqueDirectRouteDoesNotAllocateFullSearchFrontier(t *testing.T) {
	state := hugeSightBenchmarkState()
	state.Players = []Player{{ID: "a", Controller: ControllerHuman}}
	state.Units = []Unit{{ID: "mover", OwnerID: "a", TileID: "0,0", Domain: DomainLand, Movement: 100, MaxMovement: 100, VisibilityRange: 300}}
	runtime := &rules.RuntimeRules{Starter: rules.RuntimeStarter{Movement: 100}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 1, Domains: []string{DomainLand}}}}}
	order := MovementOrder{PlayerID: "a", UnitID: "mover", UnitIDs: []string{"mover"}, TileID: "0,0", TargetX: 64, TargetY: 64}
	allocations := testing.AllocsPerRun(3, func() {
		next, ok := nextMovementStep(state, order, runtime)
		if !ok || next.ID != "1,1" {
			t.Fatal("wrong unique first step", next.ID, ok)
		}
	})
	// Wide allowance for sight and bounded geometry preparation, but not one
	// frontier entry per visited node in an unnecessary complete search.
	if allocations > 1000 {
		t.Fatal("unique flat prefix allocated a full search frontier", allocations)
	}
}
