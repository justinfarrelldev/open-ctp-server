package visibility

import "testing"

// CPU projection-family kernels on9800 cells, not command/SQL/whole-turn gates.
func BenchmarkLegacyTradeActions9800(b *testing.B) {
	state, p := legacyTradePreparationFixture(b, 16)
	for _, prepared := range []bool{false, true} {
		name := "frozen_city_pair_reads"
		if prepared {
			name = "shared_rule_and_tile_preparation"
		}
		b.Run(name, func(b *testing.B) {
			expected := 16 * 15
			work := func() {
				var actions []ActionProjection
				if prepared {
					actions = tradeRouteActions(state, p, "a")
				} else {
					actions = frozenOriginalTradeRouteActions(state, p, "a")
				}
				if len(actions) != expected {
					b.Fatal("incomplete trade output", len(actions))
				}
			}
			work()
			b.ReportAllocs()
			b.ResetTimer()
			for n := 0; n < b.N; n++ {
				work()
			}
		})
	}
}
