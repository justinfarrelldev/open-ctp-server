package retail

import (
	"context"
	"reflect"
	"sync"
	"testing"
)

func TestObserverAnalysisForeignEconomicExtremaCannotBreakOwnTies(t *testing.T) {
	// AI-001: even explicitly supplied foreign economics cannot enter own-city
	// normalization. Hidden/unobserved data is absent entirely from this API.
	input := riskAnalysisFixture()
	input.Cities = input.Cities[1:]
	input.Cities = append(input.Cities, AnalysisCity{ID: "foreign", OwnerID: "enemy", X: 3, Value: analysisNumber(10), Metrics: &AnalysisCityMetrics{Production: 1, Commerce: 1000, Growth: 999, Happiness: 0}})
	first, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := first.CityRanks("near")
	input.Cities[1].Metrics = &AnalysisCityMetrics{Production: 100000, Growth: -10000, Commerce: 1, Happiness: 1000}
	second, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := second.CityRanks("near")
	if got != want || got.Production != 0 || got.Growth != 0 || got.Commerce != 0 {
		t.Fatalf("foreign extrema changed own ranks: before=%+v after=%+v", want, got)
	}
}
func TestObserverAnalysisRetainsFirstRiskTieAndMissingIntelligence(t *testing.T) {
	input := AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Relations: analysisRelations(), Forces: []AnalysisForce{{ID: "foe", OwnerID: "enemy", Attack: 100, Estimated: true}}, Cities: []AnalysisCity{{ID: "z-first", OwnerID: "own", Value: analysisNumber(10)}, {ID: "a-last", OwnerID: "own", Value: analysisNumber(10)}}}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	id, percent, ok := model.MostAtRiskCity("enemy")
	if !ok || id != "z-first" || percent != 100 {
		t.Fatalf("first source tie=%s %d %v", id, percent, ok)
	}
	if !model.Maxima().Estimated {
		t.Fatal("estimated observation passed as hidden actual strength")
	}
	input.Cities[1].Value = nil
	model, err = NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := model.MostAtRiskCity("enemy"); ok {
		t.Fatal("unknown city value permitted a complete most-risk selection")
	}
}
func TestObserverAnalysisConcurrentReadsAndDeterministicRebuild(t *testing.T) {
	input := riskAnalysisFixture()
	first, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first.Maxima(), second.Maxima()) {
		t.Fatal("analysis rebuild changed maxima")
	}
	var wait sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for query := 0; query < 50; query++ {
				a, ok := first.CityRanks("far")
				b, other := second.CityRanks("far")
				if !ok || !other || a != b {
					t.Error("analysis read changed ranks")
				}
				if a, _ := first.At(3, 0); a.Threat != 1000 {
					t.Error("analysis read changed influence")
				}
			}
		}()
	}
	wait.Wait()
}
