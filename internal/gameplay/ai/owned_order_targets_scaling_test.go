package ai

import (
	"context"
	"fmt"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
	"testing"
)

func BenchmarkPreparedObservedNativeCityOrderQueries(b *testing.B) {
	for _, width := range []int{4, retail.MaxAnalysisGridCells} {
		b.Run(fmt.Sprint(width), func(b *testing.B) {
			input := ownedOrderFixture()
			input.Projection.World.Width = width
			input.Projection.World.Height = 1
			input.Projection.World.WrapX = false
			input.Projection.Cities = []visibility.CityProjection{{ID: "foreign", OwnerID: "enemy", TileID: "target"}}
			tester, err := NewOwnedOrderTester(context.Background(), input)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result, err := tester.TestObserved(context.Background(), "army:stack", "ORDER_SUE", retail.OrderArmy, "target")
				if err != nil || !result.Decision.Known || result.Decision.Value != retail.GoalOrderOK {
					b.Fatal("native observed city query lost current facts", err)
				}
			}
		})
	}
}
