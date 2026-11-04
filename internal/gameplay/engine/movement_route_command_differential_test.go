package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestRetainedPrefixOptimizationMatchesUnoptimizedBodiesAndNotices(t *testing.T) {
	for _, ai := range []bool{false, true} {
		for _, scenario := range []string{"line", "diagonal", "detour", "unknown", "zoc", "fuel", "blocked", "exhausted", "legacy-id", "legacy-coordinate"} {
			t.Run(fmt.Sprint(ai, scenario), func(t *testing.T) {
				s := playerGeometryMovementState(t)
				if ai {
					s.Players[0].Controller = ControllerAI
				}
				order := MovementOrder{PlayerID: "player-a", UnitID: "traveller", UnitIDs: []string{"traveller"}, TileID: "4,4", TargetX: 7, TargetY: 4, CommandID: "real-order"}
				switch scenario {
				case "diagonal":
					order.TargetY = 7
				case "detour":
					for n := range s.Tiles {
						if s.Tiles[n].ID == "5,4" || s.Tiles[n].ID == "6,4" {
							s.Tiles[n].Terrain = TerrainForest
						}
					}
				case "unknown":
					s.Units[0].VisibilityRange = 1
				case "zoc":
					s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: "6,5", Domain: DomainLand, ZOC: true})
				case "fuel":
					s.Units[0].MaxFuel = 5
					s.Units[0].Fuel = 1
				case "blocked":
					s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: "7,4", Domain: DomainLand})
				case "legacy-id":
					s.Tiles = append(s.Tiles, Tile{ID: "5,4", X: 8, Y: 8, Terrain: TerrainForest, Open: true})
				case "legacy-coordinate":
					s.Tiles = append(s.Tiles, Tile{ID: "alias", X: 5, Y: 4, Terrain: TerrainPlains, Open: true})
				case "exhausted":
					s.Units[0].Movement = 0
					s.Units[0].FirstMove = nil
				}
				r, err := runtimeRulesForState(s)
				if err != nil {
					t.Fatal(err)
				}
				optimized, err := cloneOwnedState(s)
				if err != nil {
					if scenario != "legacy-id" {
						t.Fatal(err)
					}
					// Query helpers preserve FIRST aliases; command admission STILL
					// rejects duplicate IDs instead of promoting them to gameplay.
					if _, sameErr := cloneOwnedState(s); sameErr == nil {
						t.Fatal("duplicate IDs bypassed ordinary clone admission")
					}
					return
				}
				reference, err := cloneOwnedState(s)
				if err != nil {
					t.Fatal(err)
				}
				actualOrder, expectedOrder := order, order
				got := advanceMovementOrder(&optimized, &actualOrder, r)
				want := referenceAdvanceMovementOrderFullSearch(&reference, &expectedOrder, r)
				if got != want || actualOrder.TileID != expectedOrder.TileID || canonicalStateHashForTest(t, optimized) != canonicalStateHashForTest(t, reference) {
					t.Fatal("optimization changed body/budget/wait/stop/completion/RNG", got, want, actualOrder, expectedOrder)
				}
			})
		}
	}
}

// Frozen pre-optimization ordinary loop. Only the planner call is explicitly
// forced to full A*; all real movement bodies and notices remain identical.
func referenceAdvanceMovementOrderFullSearch(state *State, order *MovementOrder, runtime *rules.RuntimeRules) bool {
	if !movementOrderValid(*state, *order) {
		movementOrderNotice(state, *order, "stopped")
		return false
	}
	for step := 0; step <= len(state.Tiles); step++ {
		from, ok := tileByID(*state, order.TileID)
		if !ok {
			break
		}
		if from.X == order.TargetX && from.Y == order.TargetY {
			movementOrderNotice(state, *order, "completed")
			return false
		}
		prepared, known := prepareMovementRoute(*state, *order, runtime, nil)
		if !known {
			break
		}
		to, found := prepared.search()
		if !found {
			break
		}
		cost, ok := terrainCost(*state, runtime, to.ID)
		if !ok {
			break
		}
		canAfford, impossible := true, false
		for _, id := range order.UnitIDs {
			member, _ := unitByID(*state, id)
			cost := UnitStepCost(runtime.Movement.RetailMovementVersion, member.Domain, cost)
			first := member.FirstMove
			if runtime.Movement.RetailMovementVersion != 1 {
				first = nil
			}
			if _, admitted := MovementRemaining(member.Movement, cost, first); !admitted {
				canAfford = false
				if runtime.Movement.RetailMovementVersion != 1 && refreshedUnitMovement(*state, *member, runtime.Starter.Movement) < cost {
					impossible = true
				}
			}
			if member.MaxFuel > 0 && member.Fuel < cost {
				canAfford = false
				if member.MaxFuel < cost || !unitCanRefuel(*state, *member) {
					impossible = true
				}
			}
		}
		if impossible {
			break
		}
		if !canAfford {
			return true
		}
		if err := moveUnit(state, order.PlayerID, moveUnitPayload{UnitID: order.UnitID, Path: []string{to.ID}}, runtime); err != nil {
			break
		}
		order.TileID = to.ID
		if to.X == order.TargetX && to.Y == order.TargetY {
			movementOrderNotice(state, *order, "completed")
			return false
		}
		movers := make([]*Unit, 0, len(order.UnitIDs))
		for _, id := range order.UnitIDs {
			unit, _ := unitByID(*state, id)
			movers = append(movers, unit)
		}
		if !moversIgnoreZOC(movers) && inEnemyZOC(*state, runtime, order.PlayerID, to.ID, movementDomains(*state, *movers[0])) {
			break
		}
	}
	movementOrderNotice(state, *order, "stopped")
	return false
}
