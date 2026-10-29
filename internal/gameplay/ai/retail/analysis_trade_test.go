package retail

import (
	"context"
	"reflect"
	"testing"
)

func tradeAnalysisFixture() AnalysisObservation {
	ownPath := [][2]int{{0, 0}, {1, 0}, {2, 0}}
	allyPath := [][2]int{{1, 0}}
	return AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 3, Height: 1, Resolution: 1}, Relations: analysisRelations(), Cities: []AnalysisCity{{ID: "home", OwnerID: "own", Value: analysisNumber(100)}}, Routes: []AnalysisTradeRoute{
		{ID: "own-route", OwnerID: "own", Value: analysisNumber(10), Path: &ownPath, PiracyKnown: true, Pirate: &AnalysisPirate{PlayerID: "enemy", X: 1}},
		{ID: "ally-route", OwnerID: "ally", Value: analysisNumber(5), Path: &allyPath, PiracyKnown: true, Pirate: &AnalysisPirate{PlayerID: "enemy", X: 1}},
	}}
}
func TestObserverTradeRiskScalingAndPiracyValue(t *testing.T) {
	// Source: MapAnalysis::BeginTurn/AddPiracyIncome, trade/piracy accessors.
	// 10/3*1000 truncates to3333 per cell: total9999/1000 truncates to9.
	// Trade and loss grids are NOT relaxed. Pirate income also adds asset value.
	input := tradeAnalysisFixture()
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	stats, ok := model.TradeStats("own")
	if !ok || !stats.RiskKnown || !stats.PiracyKnown || stats.AtRiskTotal != 9 || stats.AtRiskMaximum != 3 || stats.PiracyLossTotal != 10 || stats.PiracyLossMaximum != 10 {
		t.Fatalf("trade stats=%+v %v", stats, ok)
	}
	at, known := model.TradeAtRisk("own", 1, 0)
	if !known || at != 3 {
		t.Fatalf("per-cell risk=%d %v", at, known)
	}
	loss, known := model.PiracyLoss("own", 1, 0)
	if !known || loss != 10 {
		t.Fatalf("piracy loss=%d %v", loss, known)
	}
	loss, known = model.PiracyLoss("own", 0, 0)
	if !known || loss != 0 {
		t.Fatal("piracy loss was relaxed")
	}
	income, known := model.PiracyIncome("enemy", "own")
	if !known || income != 10 {
		t.Fatalf("pirate/victim income=%d %v", income, known)
	}
	income, known = model.PiracyIncome("enemy", "ally")
	if !known || income != 5 {
		t.Fatalf("independent victim income=%d %v", income, known)
	}
	values, _ := model.At(1, 0)
	if values.EnemyValue != 15 {
		t.Fatalf("pirate asset value=%+v", values)
	}
	// AI-019: a later pirate actor must not clear credits from earlier victims.
	reordered := input
	reordered.Relations = append([]AnalysisRelation(nil), input.Relations...)
	reordered.Relations[0], reordered.Relations[2] = reordered.Relations[2], reordered.Relations[0]
	other, err := NewObserverAnalysis(context.Background(), reordered)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(model.Maxima(), other.Maxima()) {
		t.Fatal("actor clear order changed piracy value")
	}
	(*input.Routes[0].Path)[0] = [2]int{2, 0}
	*input.Routes[0].Value = 999
	input.Routes[0].Pirate.X = 2
	stats2, _ := model.TradeStats("own")
	if stats2 != stats {
		t.Fatal("trade analysis aliases input")
	}
}
func TestObserverTradeUnknownAndEmptyPathsAreNotZeroIntelligence(t *testing.T) {
	// AI-004: nil path is unknown; known empty path is unusable, never division
	// by zero or hidden canonical-route lookup. Other accounting remains usable.
	for _, empty := range []bool{false, true} {
		input := tradeAnalysisFixture()
		input.Routes[0].Path = nil
		if empty {
			path := [][2]int{}
			input.Routes[0].Path = &path
		}
		model, err := NewObserverAnalysis(context.Background(), input)
		if err != nil {
			t.Fatal(err)
		}
		stats, _ := model.TradeStats("own")
		if stats.RiskKnown || !stats.PiracyKnown || stats.PiracyLossTotal != 10 {
			t.Fatalf("unknown-path stats=%+v", stats)
		}
		if _, known := model.TradeAtRisk("own", 0, 0); known {
			t.Fatal("missing path fabricated as zero risk")
		}
	}
	input := tradeAnalysisFixture()
	input.Routes[0].Value = nil
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	stats, _ := model.TradeStats("own")
	if stats.RiskKnown || stats.PiracyKnown {
		t.Fatal("missing private accounting treated as known")
	}
	if _, known := model.PiracyIncome("enemy", "own"); known {
		t.Fatal("unknown piracy amount became zero real income")
	}
	input = tradeAnalysisFixture()
	input.Routes[0].PiracyKnown = false
	input.Routes[0].Pirate = nil
	model, err = NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if stats, _ := model.TradeStats("own"); !stats.RiskKnown || stats.PiracyKnown {
		t.Fatalf("independent path/piracy knowledge=%+v", stats)
	}
}
func TestObserverTradeKnownNoPiracyDoesNotRequirePrivateRouteValue(t *testing.T) {
	// Known absence is not unknown amount: a non-pirated route has exactly zero
	// piracy loss/income even if its private route gold/path are unavailable.
	input := tradeAnalysisFixture()
	input.Routes[0].Value = nil
	input.Routes[0].Path = nil
	input.Routes[0].Pirate = nil
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	stats, _ := model.TradeStats("own")
	if stats.RiskKnown || !stats.PiracyKnown || stats.PiracyLossTotal != 0 {
		t.Fatalf("known no-piracy became unknown: %+v", stats)
	}
	if loss, ok := model.PiracyLoss("own", 1, 0); !ok || loss != 0 {
		t.Fatal("known absence not preserved")
	}
}

func TestObserverTradeAdmissionAndContact(t *testing.T) {
	for _, mutate := range []func(*AnalysisObservation){
		func(o *AnalysisObservation) { o.Routes[0].OwnerID = "absent" }, func(o *AnalysisObservation) { o.Routes[1].ID = o.Routes[0].ID },
		func(o *AnalysisObservation) { *o.Routes[0].Value = -1 }, func(o *AnalysisObservation) { (*o.Routes[0].Path)[0] = [2]int{9, 0} },
		func(o *AnalysisObservation) { o.Routes[0].Pirate.PlayerID = "absent" }, func(o *AnalysisObservation) { o.Routes[0].Pirate.X = 9 },
		func(o *AnalysisObservation) { o.Routes[0].PiracyKnown = false },
	} {
		input := tradeAnalysisFixture()
		mutate(&input)
		if _, err := NewObserverAnalysis(context.Background(), input); err == nil {
			t.Fatal("malformed observed route accepted")
		}
	}
	model, err := NewObserverAnalysis(context.Background(), tradeAnalysisFixture())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := model.TradeStats("unknown"); ok {
		t.Fatal("uncontacted foreign accounting returned")
	}
	if _, ok := model.PiracyIncome("unknown", "own"); ok {
		t.Fatal("uncontacted pirate intelligence returned")
	}
	if _, ok := model.TradeAtRisk("own", 9, 0); ok {
		t.Fatal("out-of-bounds trade query accepted")
	}
}
