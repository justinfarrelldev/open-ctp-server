package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/topology"
)

// CPU-only pinned influence boundary, not command/SQL/native annual/whole turn.
func BenchmarkCompleteInfluenceBoundary9800(b *testing.B) {
	for _, cities := range []int{1, 32} {
		b.Run(fmt.Sprint(cities), func(b *testing.B) {
			grid, _ := topology.New(topology.Flat, 100, 98)
			state := State{Topology: &grid}
			runtime := &rules.RuntimeRules{CityTerritory: &rules.RuntimeCityTerritory{Version: rules.CityTerritoryVersion, Sizes: []rules.RuntimeCityInfluenceSize{{ID: "one", Population: 10, IntRadius: 2, SquaredRadius: 5}}}}
			for n := 0; n < 9800; n++ {
				state.Tiles = append(state.Tiles, Tile{ID: fmt.Sprint(n), X: n % 100, Y: n / 100})
			}
			for n := 0; n < cities; n++ {
				state.Cities = append(state.Cities, City{ID: fmt.Sprint("city-", n), TileID: fmt.Sprint(505 + n*201), OwnerID: "a", Population: 1})
			}
			refreshCityInfluence(&state, runtime)
			for _, scoped := range []bool{false, true} {
				b.Run(fmt.Sprint(scoped), func(b *testing.B) {
					b.ReportAllocs()
					for n := 0; n < b.N; n++ {
						if scoped {
							before := captureCityInfluenceDependencies(state, runtime)
							if !before.unchanged(state, runtime) {
								b.Fatal("unchanged complete input differs")
							}
						} else {
							refreshCityInfluence(&state, runtime)
						}
					}
				})
			}
		})
	}
}
