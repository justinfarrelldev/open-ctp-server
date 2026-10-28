package retail

import (
	"context"
	"strconv"
	"testing"
)

func rankQueryFixture(t *testing.T, count int) *ObserverAnalysis {
	t.Helper()
	input := AnalysisObservation{ViewerID: "own", Grid: AnalysisGridConfig{Width: 1, Height: 1, Resolution: 1}, Relations: []AnalysisRelation{{PlayerID: "own", Allied: true, Neutral: true}}}
	for i := 0; i < count; i++ {
		input.Cities = append(input.Cities, AnalysisCity{ID: "city-" + strconv.Itoa(i), OwnerID: "own", Value: analysisNumber(0), Metrics: &AnalysisCityMetrics{Production: int64(i), Growth: int64(count - i), Commerce: int64(i), Happiness: 73}})
	}
	model, err := NewObserverAnalysis(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	return model
}
func TestObserverAnalysisRankLookupDoesNotRescanCities(t *testing.T) {
	// Source: BeginTurn prepares city extrema; Get*Rank reads them in O(1).
	// A per-query scan turns a whole governor's city ranking into quadratic work.
	// Compare repeated in-process benchmark queries across a 20x city increase;
	// generous 5x tolerance allows scheduler/race overhead but not a city census.
	small, large := rankQueryFixture(t, 100), rankQueryFixture(t, 2000)
	measure := func(model *ObserverAnalysis) int64 {
		result := testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, ok := model.CityRanks("city-0"); !ok {
					b.Fatal("own city rank absent")
				}
			}
		})
		return result.NsPerOp()
	}
	smaller, larger := measure(small), measure(large)
	t.Logf("rank lookup:100 cities=%dns,2000 cities=%dns", smaller, larger)
	if smaller <= 0 || larger > smaller*5 {
		t.Fatalf("rank lookup rescans cities: 20x roster caused %.2fx query cost", float64(larger)/float64(smaller))
	}
}
