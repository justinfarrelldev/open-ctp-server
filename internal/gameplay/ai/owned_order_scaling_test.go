package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"testing"
)

func BenchmarkOwnedOrderTesterPreparedSparseQueries(b *testing.B) {
	for _, width := range []int{4, retail.MaxAnalysisGridCells} {
		b.Run(fmt.Sprint(width), func(b *testing.B) {
			input := ownedOrderFixture()
			input.Projection.World.Width = width
			input.Projection.World.Height = 1
			input.Projection.World.WrapX = false
			tester, err := NewOwnedOrderTester(context.Background(), input)
			if err != nil {
				b.Fatal(err)
			}
			target := knownOrderTarget(input, "ORDER_SUE", retail.OrderArmy)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result, err := tester.Test(context.Background(), target)
				if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK {
					b.Fatal("native prepared query lost exact owned facts", err)
				}
			}
		})
	}
}
