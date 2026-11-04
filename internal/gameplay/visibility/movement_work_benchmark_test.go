package visibility

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

// CPU-only viewer kernels, not network/auth/storage/full request/AI-turn gates.
func BenchmarkMoveActions9800x100(b *testing.B) {
	p := navigationFixture(100, 98)
	p.Units = nil
	for n := 0; n < 100; n++ {
		p.Units = append(p.Units, UnitProjection{ID: fmt.Sprint(n), OwnerID: "a", TileID: p.Tiles[n*3].ID, Domain: engine.DomainLand, Movement: 300})
	}
	tiles := projectedTiles(p)
	b.Run("reference_full_scan", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			total := 0
			for _, u := range p.Units {
				total += len(referenceMoveActionsFullScan(p, tiles, u))
			}
			if total == 0 {
				b.Fatal("no actions measured")
			}
		}
	})
	b.Run("indexed_neighbors", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			index := prepareActionNeighborhood(p)
			total := 0
			for _, u := range p.Units {
				total += len(moveActions(p, tiles, u, index))
			}
			if total == 0 {
				b.Fatal("no actions measured")
			}
		}
	})
}
func BenchmarkPlanningZOC9800(b *testing.B) {
	s := requestWorkWorld()
	s.Cities = nil
	s.Units = []engine.Unit{{ID: "source", OwnerID: "b", TileID: s.Tiles[4900].ID, ZOC: true}}
	visible := map[string]bool{}
	planning := map[string]*TilePlanning{}
	for _, tile := range s.Tiles {
		visible[tile.ID] = true
		planning[tile.ID] = &TilePlanning{Cost: 1}
	}
	b.Run("reference_id_scans", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			referencePlanningZOC(s, "a", visible, planning)
		}
	})
	b.Run("indexed_neighbors", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; n < b.N; n++ {
			markPlanningEnemyZOC(s, "a", visible, planning)
		}
	})
}
