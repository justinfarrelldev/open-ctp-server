package visibility

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestNeighborActionPayloadsMatchFrozenOriginalFamilies(t *testing.T) {
	positive := 0
	for _, shape := range []string{"", topology.Flat, topology.Earth, topology.Donut} {
		for seed := 0; seed < 16; seed++ {
			t.Run(fmt.Sprint(shape, "/", seed), func(t *testing.T) {
				p := navigationFixture(7, 5)
				if shape != "" {
					p.World = &WorldProjection{MapShape: shape, Width: 7, Height: 5, WrapX: shape != topology.Flat, WrapY: shape == topology.Donut}
				}
				p.Diplomacy = &DiplomacyProjection{PublicWorks: 20}
				p.Cities = []CityProjection{{ID: "city-a", OwnerID: "a", TileID: p.Tiles[0].ID}, {ID: "second", OwnerID: "a", TileID: p.Tiles[1].ID}}
				p.Rules.TerrainImprovements = []rules.RuntimeTerrainImprovementDefinition{{ID: "farm", BuildTurns: 1, PublicWorksCost: 1, AllowedTerrains: []string{engine.TerrainPlains}}, {ID: "road", BuildTurns: 2, PublicWorksCost: 2}}
				for n := range p.Tiles {
					p.Tiles[n].Terrain = engine.TerrainPlains
					p.Tiles[n].Pollution = 2
					if (n+seed)%5 == 0 {
						p.Tiles[n].Terrain = engine.TerrainForest
					}
					if (n+seed)%7 == 0 {
						p.Tiles[n].Stale = true
					}
					if (n+seed)%11 == 0 {
						p.Tiles[n].Overlays = []TileOverlayProjection{{Kind: "terraform", Remaining: 1}}
					}
				}
				if seed%4 == 0 {
					coincident := p.Tiles[0]
					coincident.ID = "coincident-different-id"
					p.Tiles = append(p.Tiles, coincident)
				}
				if seed%4 == 1 {
					alias := p.Tiles[0]
					alias.X = 4
					alias.Y = 3
					p.Tiles = append(p.Tiles, alias)
				}
				if seed%4 == 2 {
					p.Tiles = append(p.Tiles, TileProjection{ID: "outside", X: 8, Y: 8, Terrain: engine.TerrainPlains, Pollution: 2})
				}
				if seed%4 == 3 {
					for i, j := 0, len(p.Tiles)-1; i < j; i, j = i+1, j-1 {
						p.Tiles[i], p.Tiles[j] = p.Tiles[j], p.Tiles[i]
					}
				}
				worker := p.Units[0]
				worker.Effects = []engine.Effect{{Kind: engine.EffectSpecialTerraform, Value: 2}, {Kind: engine.EffectSpecialTerraformTurns, Value: 1}, {Kind: engine.EffectSpecialCreatePark}}
				ship := UnitProjection{ID: "ship", OwnerID: "a", TileID: worker.TileID, Domain: engine.DomainSea}
				cargo := worker
				cargo.ID = "cargo"
				cargo.TransportID = ship.ID
				p.Units = append(p.Units, ship, cargo)
				tiles, units := projectedTiles(p), projectedUnits(p)
				comparisons := []struct {
					name      string
					got, want []ActionProjection
				}{
					{"public-works", publicWorksTerrainActions(p, "a"), frozenOriginalPublicWorksTerrainActions(p, "a")},
					{"terraform", terrainActions(p, tiles, worker), frozenOriginalTerrainActions(p, tiles, worker)},
					{"park", createParkActions(p, tiles, worker), frozenOriginalCreateParkActions(p, tiles, worker)},
					{"landing", disembarkActions(p, tiles, units, cargo), frozenOriginalDisembarkActions(p, tiles, units, cargo)},
				}
				for _, comparison := range comparisons {
					positive += len(comparison.want)
					if !reflect.DeepEqual(comparison.got, comparison.want) {
						t.Fatal("exact original action/payload/order/knownness differs", comparison.name, comparison.got, comparison.want)
					}
				}
			})
		}
	}
	if positive == 0 {
		t.Fatal("oracle comparisons were vacuous")
	}
}
