package engine

import (
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// CPU routing kernels only, not command bodies, persistence or whole AI turns.
func BenchmarkRetainedRoutePrefix9800(b *testing.B) {
	s := hugeSightBenchmarkState()
	s.Players = []Player{{ID: "a", Controller: ControllerHuman}}
	s.Units = []Unit{{ID: "mover", OwnerID: "a", TileID: "0,0", Domain: DomainLand, Movement: 100, MaxMovement: 100, VisibilityRange: 300}}
	r := &rules.RuntimeRules{Starter: rules.RuntimeStarter{Movement: 100}, Movement: rules.RuntimeMovement{Configured: true, RetailMovementVersion: 1, Terrains: []rules.RuntimeTerrain{{ID: TerrainPlains, Cost: 1, Domains: []string{DomainLand}}}}}
	order := MovementOrder{PlayerID: "a", UnitID: "mover", UnitIDs: []string{"mover"}, TileID: "0,0", TargetX: 64, TargetY: 64}
	for _, optimized := range []bool{false, true} {
		name := "full_search"
		if optimized {
			name = "revalidated_unique_prefix"
		}
		b.Run(name, func(b *testing.B) {
			walk := func() {
				state := s
				state.Units = append([]Unit(nil), s.Units...)
				current := order
				var geometry *movementRouteGeometry
				for step := 0; step < 64; step++ {
					if optimized {
						geometry = prepareMovementRouteGeometry(state, geometry)
					}
					prepared, ok := prepareMovementRoute(state, current, r, geometry)
					if !ok {
						b.Fatal("missing preparation")
					}
					var next Tile
					var found bool
					if optimized {
						next, found = prepared.minimumDirectPrefix()
					} else {
						next, found = prepared.search()
					}
					if !found {
						b.Fatal("route not measured")
					}
					state.Units[0].TileID = next.ID
					current.TileID = next.ID
				}
				if state.Units[0].TileID != "64,64" {
					b.Fatal("wrong endpoint")
				}
			}
			walk() // Warm each mode's full sight/footprint sequence equally.
			b.ReportAllocs()
			b.ResetTimer()
			for n := 0; n < b.N; n++ {
				walk()
			}
		})
	}
}
