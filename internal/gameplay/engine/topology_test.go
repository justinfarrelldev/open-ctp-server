package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestWrappedMovementAndPersistence(t *testing.T) {
	for _, shape := range []string{"earth", "donut", "flat"} {
		t.Run(shape, func(t *testing.T) {
			state := journeyState(t)
			state.Tiles = state.Tiles[:8]
			state.Cities[0].TileID = "t4"
			grid, _ := topology.New(shape, 8, 1)
			state.Topology = &grid
			raw, err := CanonicalStateJSON(state)
			if err != nil {
				t.Fatal(err)
			}
			state, err = DecodeCanonicalStateJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			state = runtimeApply(t, state, "player-a", CommandSetMovementOrder, map[string]any{"unit_id": "traveller", "target_x": 7, "target_y": 0})
			unit, _ := unitByID(state, "traveller")
			want := "t7"
			if shape == "flat" {
				want = "t1"
			}
			if unit.TileID != want {
				t.Fatalf("got %s want %s", unit.TileID, want)
			}
		})
	}
}

func TestVerticalAndManualWrappedMovement(t *testing.T) {
	for _, shape := range []string{"earth", "donut", "flat"} {
		t.Run(shape, func(t *testing.T) {
			s := journeyState(t)
			s.Tiles = s.Tiles[:8]
			s.Cities[0].TileID = "t4"
			for i := range s.Tiles {
				s.Tiles[i].Y = s.Tiles[i].X
				s.Tiles[i].X = 0
			}
			grid, _ := topology.New(shape, 1, 8)
			s.Topology = &grid
			moved := runtimeApply(t, s, "player-a", CommandSetMovementOrder, map[string]any{"unit_id": "traveller", "target_x": 0, "target_y": 7})
			want := "t1"
			if shape == "donut" {
				want = "t7"
			}
			if moved.Units[0].TileID != want {
				t.Fatalf("vertical got %s", moved.Units[0].TileID)
			}
			payload := map[string]any{"unit_id": "traveller", "path": []string{"t7"}}
			if shape == "donut" {
				moved = runtimeApply(t, s, "player-a", CommandMoveUnit, payload)
				if moved.Units[0].TileID != "t7" {
					t.Fatal("manual seam failed")
				}
			} else if err := runtimeApplyExpectError(t, s, "player-a", CommandMoveUnit, payload); err == nil {
				t.Fatal("bounded seam accepted")
			}
			if err := runtimeApplyExpectError(t, s, "player-a", CommandSetMovementOrder, map[string]any{"unit_id": "traveller", "target_x": 0, "target_y": 8}); err == nil {
				t.Fatal("noncanonical target accepted")
			}
		})
	}
}

func TestWrappedRiverGeometry(t *testing.T) {
	s := task10State()
	g, _ := topology.New("donut", 8, 6)
	s.Topology = &g
	s.Tiles = []Tile{{ID: "a", Terrain: TerrainPlains, River: true}, {ID: "b", X: 7, Terrain: TerrainPlains, River: true}, {ID: "c", Y: 5, Terrain: TerrainPlains, River: true}}
	inspector, err := NewInspector(s)
	if err != nil {
		t.Fatal(err)
	}
	if got := inspector.Tile("a").RiverGeometry; got == nil || got.Edges != 6 {
		t.Fatalf("seam river %+v", got)
	}
}

func TestWrappedLOSAndCityRadius(t *testing.T) {
	g, _ := topology.New("earth", 8, 6)
	s := State{Topology: &g, Tiles: []Tile{{ID: "a", X: 0, Y: 2}, {ID: "b", X: 7, Y: 2}, {ID: "forest", X: 6, Y: 2, Terrain: TerrainForest}, {ID: "c", X: 5, Y: 2}}}
	if !combatHasLOS(s, s.Tiles[0], s.Tiles[1]) {
		t.Fatal("seam blocks LOS")
	}
	if combatHasLOS(s, s.Tiles[0], s.Tiles[3]) {
		t.Fatal("forest does not block wrapped LOS")
	}
	visited := map[string]bool{}
	floodCityRadius(&s, newTerritoryGrid(&s), s.Tiles[0], 1, 1, func(tile *Tile) bool { visited[tile.ID] = true; return true })
	if !visited["b"] {
		t.Fatal("city radius does not cross seam")
	}
	// Unequal x/y distances must terminate rather than running past the target.
	s.Topology = nil
	s.Tiles = []Tile{{ID: "a"}, {ID: "mid", X: 1, Y: 1}, {ID: "end", X: 2, Y: 1}}
	if !combatHasLOS(s, s.Tiles[0], s.Tiles[2]) {
		t.Fatal("unequal-axis LOS failed")
	}
}
