package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestInfluenceDependenciesIncludeActualGeometryTopologyAndRetainedClaims(t *testing.T) {
	state, runtime := territoryState(t)
	state.Cities = []City{{ID: "home", OwnerID: "player-a", TileID: "0,0", Population: 1}}
	before := captureCityInfluenceDependencies(state, runtime)
	changes := map[string]func(*State){
		"coordinate":     func(s *State) { s.Tiles[0].X++ },
		"tile-id":        func(s *State) { s.Tiles[0].ID = "different" },
		"claim":          func(s *State) { s.Tiles[0].InfluenceCityID = "home" },
		"national-owner": func(s *State) { s.Tiles[0].OwnerID = "player-b" },
		"map-membership": func(s *State) { s.Tiles = s.Tiles[:len(s.Tiles)-1] },
		"topology":       func(s *State) { grid, _ := topology.New(topology.Donut, 7, 7); s.Topology = &grid },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			after := state
			after.Tiles = append([]Tile(nil), state.Tiles...)
			change(&after)
			if before.unchanged(after, runtime) {
				t.Fatal("actual influence dependency changed without invalidation", name)
			}
		})
	}
	// Fields not consumed by the flood-fill must not force work.
	after := state
	after.Tiles = append([]Tile(nil), state.Tiles...)
	after.Tiles[0].Pollution++
	after.Tiles[0].Terrain = TerrainForest
	if !before.unchanged(after, runtime) {
		t.Fatal("unrelated terrain/pollution invalidated geometry-only influence")
	}
}

func TestInfluenceDependencySnapshotDoesNotBorrowMutableGeometry(t *testing.T) {
	state, runtime := territoryState(t)
	before := captureCityInfluenceDependencies(state, runtime)
	state.Tiles[0].X++
	if before.unchanged(state, runtime) {
		t.Fatal("dependency snapshot borrowed mutable tile backing")
	}
}
