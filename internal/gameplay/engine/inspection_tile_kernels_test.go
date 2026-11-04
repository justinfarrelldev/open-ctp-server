package engine

import (
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestAlreadyLocatedTileKernelsMatchSharedOrdinaryInspection(t *testing.T) {
	s := runtimeStartedState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []*rules.RuntimeRules{nil, r} {
		for _, river := range []bool{false, true} {
			world := s
			world.Tiles = append([]Tile(nil), s.Tiles...)
			world.Tiles[0].River = river
			tile := world.Tiles[0]
			if got, want := effectiveTerrainAtTile(world, tile), EffectiveTerrain(world, tile.ID); got != want {
				t.Fatal("effective terrain differs", got, want)
			}
			for _, city := range []bool{false, true} {
				world.Cities = nil
				if city {
					world.Cities = []City{{ID: "center", OwnerID: "player-a", TileID: tile.ID, Population: 1}}
				}
				want, wantErr := terrainYieldWithRuntime(world, tile.ID, profile)
				got, gotErr := terrainYieldAtTile(world, tile, profile)
				if (gotErr != nil) != (wantErr != nil) || !reflect.DeepEqual(got, want) {
					t.Fatal("terrain yield changed", got, want, gotErr, wantErr)
				}
				want, wantErr = cityTileYieldWithRuntime(world, tile.ID, profile)
				got, gotErr = cityTileYieldAtTile(world, tile, profile)
				if (gotErr != nil) != (wantErr != nil) || !reflect.DeepEqual(got, want) {
					t.Fatal("city terrain yield changed", got, want, gotErr, wantErr)
				}
				wc, wk := terrainCost(world, profile, tile.ID)
				gc, gk := terrainCostAtTile(world, profile, tile)
				if wc != gc || wk != gk {
					t.Fatal("movement cost changed", gc, gk, wc, wk)
				}
			}
		}
	}
}
