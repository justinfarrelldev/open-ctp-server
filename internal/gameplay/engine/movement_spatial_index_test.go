package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

func TestMovementSpatialIndexMatchesOrdinaryEntryAndZOCWithoutHiddenUnitPromotion(t *testing.T) {
	for _, shape := range []string{topology.Flat, topology.Earth, topology.Donut} {
		t.Run(shape, func(t *testing.T) {
			s := playerGeometryMovementState(t)
			s.Topology = &topology.Grid{Shape: shape, Width: 9, Height: 9}
			s.Tiles = s.Tiles[:81]
			s.Units = append(s.Units, Unit{ID: "enemy", OwnerID: "player-b", TileID: "0,0", Domain: DomainLand, ZOC: true}, Unit{ID: "cargo", OwnerID: "player-b", TileID: "3,3", Domain: DomainLand, ZOC: true, TransportID: "carrier"})
			r, err := runtimeRulesForState(s)
			if err != nil {
				t.Fatal(err)
			}
			index := prepareMovementSpatialIndex(s, "player-a", r)
			leader, _ := unitByID(s, "traveller")
			movers := []*Unit{leader}
			domains := movementDomains(s, *leader)
			for _, tile := range s.Tiles {
				if got, want := index.inEnemyZOC(s, r, "player-a", tile, domains), inEnemyZOC(s, r, "player-a", tile.ID, domains); got != want {
					t.Fatal("indexed ZOC", tile.ID, got, want)
				}
				if got, want := index.canEnter(s, r, "player-a", movers, domains, tile), canEnterMovementTile(s, r, "player-a", movers, domains, tile); got != want {
					t.Fatal("indexed destination", tile.ID, got, want)
				}
			}
			// Routing's detector-filtered state is the authority: no index may restore
			// a foreign actor filtered before preparation, even at a known coordinate.
			s.Units = s.Units[:1]
			filtered := prepareMovementSpatialIndex(s, "player-a", r)
			for _, tile := range s.Tiles {
				if filtered.inEnemyZOC(s, r, "player-a", tile, domains) {
					t.Fatal(fmt.Sprint("filtered enemy became ZOC at ", tile.ID))
				}
			}
		})
	}
}

func TestMovementSpatialIndexTinyWrappedZOCMatchesUnindexedDomains(t *testing.T) {
	for _, shape := range []string{topology.Flat, topology.Earth, topology.Donut} {
		for _, size := range [][2]int{{1, 1}, {1, 3}, {2, 2}} {
			t.Run(fmt.Sprint(shape, size), func(t *testing.T) {
				s := playerGeometryMovementState(t)
				s.Topology = &topology.Grid{Shape: shape, Width: size[0], Height: size[1]}
				s.Tiles = nil
				for y := 0; y < size[1]; y++ {
					for x := 0; x < size[0]; x++ {
						s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprint(x, ",", y), X: x, Y: y, Terrain: TerrainPlains})
					}
				}
				s.Units = []Unit{{ID: "zoc", OwnerID: "b", TileID: s.Tiles[0].ID, ZOC: true}}
				r, err := runtimeRulesForState(s)
				if err != nil {
					t.Fatal(err)
				}
				index := prepareMovementSpatialIndex(s, "a", r)
				for _, domain := range []string{DomainLand, DomainSea, DomainAir} {
					for _, to := range s.Tiles {
						got, want := index.inEnemyZOC(s, r, "a", to, []string{domain}), inEnemyZOC(s, r, "a", to.ID, []string{domain})
						if got != want {
							t.Fatal(to.ID, domain, got, want)
						}
					}
				}
			})
		}
	}
}
