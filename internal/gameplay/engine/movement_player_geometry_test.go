package engine

import (
	"fmt"
	"testing"
)

func TestPlayerRouteCostHasNoSkewCoordinateDiscount(t *testing.T) {
	origin := Tile{X: 3, Y: 3}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			to := Tile{X: origin.X + dx, Y: origin.Y + dy}
			if got := MovementRouteCost(origin, to, 1, 1, false, true); got != 100 {
				t.Fatalf("equal terrain orientation (%d,%d) changes primary cost: %d, want100", dx, dy, got)
			}
		}
	}
	direct := []Tile{{X: 3}, {X: 2}, {X: 1}, {X: 0}}
	zigzag := []Tile{{X: 3}, {X: 2, Y: 1}, {X: 1}, {X: 0}}
	cost := func(path []Tile) int {
		sum := 0
		for i := 1; i < len(path); i++ {
			sum += MovementRouteCost(path[i-1], path[i], 1, 1, false, true)
		}
		return sum
	}
	if cost(zigzag) < cost(direct) {
		t.Fatal("user's (-3,0) wandering route is cheaper than direct", cost(zigzag), cost(direct))
	}
}
func playerGeometryMovementState(t *testing.T) State {
	s := correctedMovementState(t)
	s.Tiles = nil
	for x := 0; x < 9; x++ {
		for y := 0; y < 9; y++ {
			s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprintf("%d,%d", x, y), X: x, Y: y, Terrain: TerrainPlains, Open: true})
		}
	}
	s.Tiles = append(s.Tiles, Tile{ID: "far", X: 50, Y: 50, Terrain: TerrainPlains, Open: true})
	s.Units[0].TileID = "4,4"
	s.Units[0].Movement = 2
	s.Units[0].MaxMovement = 2
	s.Units[0].VisibilityRange = 10
	return s
}
func TestPlayerDestinationOrdersTakeDirectAffordablePrefixAndRetainExactTarget(t *testing.T) {
	for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {-1, 1}, {1, -1}, {1, 1}} {
		t.Run(fmt.Sprint(delta), func(t *testing.T) {
			s := playerGeometryMovementState(t)
			x, y := 4+3*delta[0], 4+3*delta[1]
			s = runtimeApply(t, s, "player-a", CommandSetMovementOrder, map[string]any{"unit_id": "traveller", "target_x": x, "target_y": y})
			unit, _ := unitByID(s, "traveller")
			tile, _ := tileByID(s, unit.TileID)
			if tile.X != 4+2*delta[0] || tile.Y != 4+2*delta[1] || unit.Movement != 0 {
				t.Fatal("player order wandered or stopped before affordable direct prefix", tile, unit.Movement)
			}
			if len(s.MovementOrders) != 1 || s.MovementOrders[0].TargetX != x || s.MovementOrders[0].TargetY != y {
				t.Fatal("original clicked destination replaced/lost", s.MovementOrders)
			}
			raw, err := CanonicalStateJSON(s)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			next := runtimeApply(t, s, "player-a", CommandRoundComplete, map[string]any{})
			replayed := runtimeApply(t, restored, "player-a", CommandRoundComplete, map[string]any{})
			if canonicalStateHashForTest(t, next) != canonicalStateHashForTest(t, replayed) {
				t.Fatal("destination movement changed after restart")
			}
			unit, _ = unitByID(next, "traveller")
			tile, _ = tileByID(next, unit.TileID)
			if tile.X != x || tile.Y != y || len(next.MovementOrders) != 0 {
				t.Fatal("refreshed player journey did not reach exact destination", tile, next.MovementOrders)
			}
		})
	}
}
