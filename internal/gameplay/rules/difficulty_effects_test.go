package rules

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestDifficultyEffectsImportAllSixSourceRecords(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "ctp2", "ctp2_released_game", "ctp2_data", "default", "gamedata", "DiffDB.txt"))
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := ParseRetailStartingAdvanceDifficulties(data)
	if err != nil {
		t.Fatal(err)
	}
	for n, p := range profiles {
		if p.Effects == nil {
			t.Fatalf("%s lacks difficulty effects", p.ID)
		}
		if p.Effects.BaseContentment != 75 || p.Effects.ScienceHandicap != []int{20, 25, 25, 25, 25, 25}[n] {
			t.Fatalf("%s source effects: %+v", p.ID, p.Effects)
		}
		if p.Effects.BaseScore != []int{3600, 3800, 4000, 4200, 4400, 4600}[n] || p.Effects.BigCityOffset != []float64{6, 5, 5, 3, 2, 1}[n] {
			t.Fatalf("%s omitted source display/legacy metadata", p.ID)
		}
		if p.Effects.StartingGold != 100 {
			t.Fatal("human starting gold differs from DiffDB")
		}
		want := DifficultyScoreFactors{Feats: 100, Advances: 10, Wonders: 500, Cities0To30: 10, Cities30To100: 25, Cities100To500: 50, Cities500Plus: 100, CitiesRecaptured: 50, Population: 2000, Rank: 2000, OpponentsConquered: 500}
		if p.Effects.Score == nil || *p.Effects.Score != want {
			t.Fatalf("%s Score.cpp factors = %+v, want %+v", p.ID, p.Effects.Score, want)
		}
	}
}

func TestSourceDifficultyAheadBranchKeepsOriginalEndpointDirection(t *testing.T) {
	d := DifficultyEffects{AIAdjustmentPolicy: "ctp2-diffdb-v1", MinBehind: 1.2, MaxBehind: 0.7, MinAhead: 1.5, MaxAhead: 2}
	band := DifficultyAIBand{MinBehind: 1, MaxBehind: 0.7, MinAhead: 1, MaxAhead: 1.3}
	for _, tc := range []struct{ ratio, want float64 }{{1.5, 1.3}, {1.75, 1.15}, {2, 1}, {2.1, 1.3}} {
		if got := d.AIMultiplier(tc.ratio, band); math.Abs(got-tc.want) > 1e-6 {
			t.Fatalf("source ratio %g=%g want %g", tc.ratio, got, tc.want)
		}
	}
}

func TestLegacyDifficultyAIInterpolationIsBoundedAndContinuous(t *testing.T) {
	d := DifficultyEffects{MinBehind: 0.7, MaxBehind: 0.4, MinAhead: 0.9, MaxAhead: 1.5}
	band := DifficultyAIBand{MinBehind: 1, MaxBehind: 0.7, MinAhead: 1, MaxAhead: 1.3}
	for _, tc := range []struct{ ratio, want float64 }{{0, 0.7}, {0.4, 0.7}, {0.55, 0.85}, {0.7, 1}, {0.9, 1}, {1.2, 1.15}, {1.5, 1.3}, {5, 1.3}} {
		got := d.AIMultiplier(tc.ratio, band)
		if got-tc.want > 0.00001 || tc.want-got > 0.00001 {
			t.Fatalf("ratio %v = %v want %v", tc.ratio, got, tc.want)
		}
	}
}
