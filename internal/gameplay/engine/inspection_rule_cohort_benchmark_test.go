package engine

import (
	"context"
	"fmt"
	"testing"
)

// Entire CPU-only inspection batches, including fresh inspector/tile/cohort
// preparation. No SQL, projection legal actions, network or whole-turn claim.
func BenchmarkInspectionRuleCohortsCold9800(b *testing.B) {
	for _, dense := range []bool{false, true} {
		b.Run(fmt.Sprint(dense), func(b *testing.B) {
			state := inspectionRuleWorld(dense)
			ids := make([]string, len(state.Tiles))
			for n, tile := range state.Tiles {
				ids[n] = tile.ID
			}
			for _, prepared := range []bool{false, true} {
				b.Run(fmt.Sprint(prepared), func(b *testing.B) {
					b.ReportAllocs()
					for n := 0; n < b.N; n++ {
						inspector, err := NewInspector(state)
						if err != nil {
							b.Fatal(err)
						}
						if err := inspector.PrepareTileInspections(context.Background(), ids); err != nil {
							b.Fatal(err)
						}
						for _, id := range ids {
							var got *TileInspection
							if prepared {
								got = inspector.Tile(id)
							} else {
								got = unpreparedRuleInspection(inspector, id)
							}
							if got == nil {
								b.Fatal("known tile missing")
							}
						}
					}
				})
			}
		})
	}
}
