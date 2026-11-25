package engine

import (
	"fmt"
	"math"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func FuzzSourceProductionReplacementUsesBeginningStock(f *testing.F) {
	for _, stock := range []uint32{0, 1, 75, 100, 101, math.MaxInt32} {
		for _, penalty := range []int16{-25, 0, 25, 100, 125} {
			f.Add(stock, penalty, false)
			f.Add(stock, penalty, true)
		}
	}
	f.Fuzz(func(t *testing.T, input uint32, rawPercent int16, same bool) {
		stock := int(input & math.MaxInt32)
		percent := float64(rawPercent) / 4
		p := &ProductionTurnBaseline{Version: rules.ProductionQueuePolicyVersion, OwnerID: "a", RulesHash: fmt.Sprintf("%064x", 1), Turn: 1, Category: ProductionUnit, Stock: stock}
		city := City{StoredProduction: 7, ProductionBaseline: p}
		kind := ProductionBuilding
		if same {
			kind = ProductionUnit
		}
		r := &rules.RuntimeRules{ProductionQueuePolicy: &rules.RuntimeProductionQueuePolicy{Version: rules.ProductionQueuePolicyVersion, ChangePenaltyPercent: percent}}
		got, err := replacementProductionStock(city, ProductionItem{Kind: kind}, r)
		if err != nil {
			t.Fatal(err)
		}
		want := stock
		if !same {
			retention := 1 - .01*percent
			if retention < 0 {
				retention = 0
			}
			if retention > 1 {
				retention = 1
			}
			want = int(math.Trunc(float64(stock) * retention))
		}
		if got != want || city.StoredProduction != 7 || p.Stock != stock {
			t.Fatal("wrong source double/clamp/truncation or borrowed mutation", got, want, stock, percent)
		}
	})
}
