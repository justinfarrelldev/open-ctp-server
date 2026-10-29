package retail

import (
	"context"
	"errors"
	"math"
	"testing"
)

type tradeCancelContext struct {
	context.Context
	checks int
}

func (c *tradeCancelContext) Err() error {
	c.checks++
	if c.checks > 100 {
		return context.Canceled
	}
	return nil
}
func TestObserverTradeAdmissionBoundsAndCancellationInsidePath(t *testing.T) {
	input := tradeAnalysisFixture()
	path := make([][2]int, 1000)
	input.Routes[0].Path = &path
	ctx := &tradeCancelContext{Context: context.Background()}
	if _, err := NewObserverAnalysis(ctx, input); !errors.Is(err, context.Canceled) {
		t.Fatalf("path cancellation=%v", err)
	}
	input = tradeAnalysisFixture()
	single := [][2]int{{0, 0}}
	input.Routes[0].Path = &single
	input.Routes[0].Value = analysisNumber(math.MaxInt32)
	if _, err := NewObserverAnalysis(context.Background(), input); err == nil {
		t.Fatal("source scaled integer overflow accepted")
	}
	input = tradeAnalysisFixture()
	tooLarge := make([][2]int, MaxAnalysisGridCells)
	input.Routes[0].Path = &tooLarge
	if _, err := NewObserverAnalysis(context.Background(), input); err == nil {
		t.Fatal("unbounded cumulative trade path admitted")
	}
}
func TestObserverTradePerCellRangeChecksAfterSourceTruncation(t *testing.T) {
	// 2145336164/999*1000 is2147483647.647..., whose sint32 truncation
	// is still valid MaxInt32. Rejecting the fractional value first is wrong.
	path := make([][2]int, 999)
	for i := range path {
		path[i] = [2]int{i, 0}
	}
	input := AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 999, Height: 1, Resolution: 1}, Relations: []AnalysisRelation{{PlayerID: "own", Allied: true, Neutral: true}}, Routes: []AnalysisTradeRoute{{ID: "boundary", OwnerID: "own", Value: analysisNumber(2145336164), Path: &path, PiracyKnown: true}}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	value, ok := model.TradeAtRisk("own", 0, 0)
	if !ok || value != 2147483 {
		t.Fatalf("source truncation boundary=%d %v", value, ok)
	}
}

func TestObserverTradeCreditsOwnValueBeforeRiskDenominator(t *testing.T) {
	// Source denominator includes piracy added to own value, not merely armies
	// and cities. Collect all route credits before building/relaxing value fields.
	input := riskAnalysisFixture()
	path := [][2]int{{0, 0}}
	input.Routes = []AnalysisTradeRoute{{ID: "foreign", OwnerID: "enemy", Value: analysisNumber(80), Path: &path, PiracyKnown: true, Pirate: &AnalysisPirate{PlayerID: "own"}}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	// own base320+piracy80=400; at-risk city20 =>5%, not the prior6%.
	percent, known := model.ConventionalAtRiskValuePercent("")
	if !known || percent != 5 {
		t.Fatalf("piracy denominator=%d %v", percent, known)
	}
	input.Routes[0].Value = nil
	model, err = NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, known := model.ConventionalAtRiskValuePercent(""); known {
		t.Fatal("unknown own piracy value treated as complete denominator")
	}
}
