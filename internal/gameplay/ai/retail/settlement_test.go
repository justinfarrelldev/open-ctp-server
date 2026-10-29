package retail

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strconv"
	"testing"
)

func settlementValue(value float64) *float64 { return &value }
func settlementContinent(value int) *int     { return &value }
func settleCandidate(id string, x, y int, score float64, land bool, continent int) SettlementCandidate {
	return SettlementCandidate{ID: id, X: x, Y: y, Value: settlementValue(score), Land: land, ContinentID: settlementContinent(continent), CanSettle: true}
}
func TestSettlementSelectionSourceOrderAndCorrectedBonus(t *testing.T) {
	// Source SettleMap::GetSettleTargets: threshold is strict, stable descending
	// score order, filter spacing/caps, then re-sort after continent bonus.
	// AI-020 applies bonus/count to the kept candidate, not its incremented cursor.
	config := AnalysisGridConfig{Width: 10, Height: 10, Resolution: 1}
	candidates := []SettlementCandidate{settleCandidate("first", 0, 0, 100, true, 0), settleCandidate("same-continent", 4, 0, 99, true, 0), settleCandidate("new-continent", 8, 0, 98, true, 1), settleCandidate("threshold", 0, 4, 90, true, 2), settleCandidate("water", 4, 4, 110, false, 0)}
	result, err := SelectSettlementTargets(context.Background(), config, candidates, SettlementPolicy{MinimumScore: 90})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	var values []float64
	for _, target := range result.Targets {
		ids = append(ids, target.ID)
		values = append(values, target.Value)
	}
	if !reflect.DeepEqual(ids, []string{"first", "new-continent", "same-continent"}) || !reflect.DeepEqual(values, []float64{102, 100, 99}) {
		t.Fatalf("selection=%+v", result)
	}
	if *candidates[0].Value != 100 {
		t.Fatal("selection modified source score")
	}
	result.Targets[0].Value = 0
	again, err := SelectSettlementTargets(context.Background(), config, candidates, SettlementPolicy{MinimumScore: 90})
	if err != nil || again.Targets[0].Value != 102 {
		t.Fatal("output aliases source")
	}
}
func TestSettlementSelectionEmptySingletonAndContinentCap(t *testing.T) {
	config := AnalysisGridConfig{Width: 100, Height: 2, Resolution: 1}
	empty, err := SelectSettlementTargets(context.Background(), config, nil, SettlementPolicy{})
	if err != nil || len(empty.Targets) != 0 {
		t.Fatalf("empty list=%+v %v", empty, err)
	}
	one, err := SelectSettlementTargets(context.Background(), config, []SettlementCandidate{settleCandidate("one", 0, 0, 100, true, 0)}, SettlementPolicy{})
	if err != nil || len(one.Targets) != 1 || one.Targets[0].Value != 102 {
		t.Fatalf("singleton=%+v %v", one, err)
	}
	var candidates []SettlementCandidate
	for i := 0; i < 26; i++ {
		candidates = append(candidates, settleCandidate("land-"+strconv.Itoa(i), i, 0, float64(100-i), true, 0))
	}
	candidates = append(candidates, settleCandidate("water", 0, 1, 100, false, 0))
	result, err := SelectSettlementTargets(context.Background(), config, candidates, SettlementPolicy{Water: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Targets) != 26 {
		t.Fatalf("land/water cap=%d", len(result.Targets))
	}
	landCount := 0
	for _, target := range result.Targets {
		if target.Land {
			landCount++
		}
		if target.ID == "land-25" {
			t.Fatal("first land candidate was not counted toward cap")
		}
	}
	if landCount != 25 {
		t.Fatal("source per-land-continent cap changed")
	}
}
func TestSettlementSelectionSpacingAndTies(t *testing.T) {
	for _, tc := range []struct {
		name       string
		config     AnalysisGridConfig
		distance   int64
		candidates []SettlementCandidate
		want       []string
	}{
		{"strict-distance", AnalysisGridConfig{Width: 10, Height: 1, Resolution: 1}, 4, []SettlementCandidate{settleCandidate("z-first", 0, 0, 100, true, 0), settleCandidate("a-close", 3, 0, 100, true, 0), settleCandidate("exact", 4, 0, 100, true, 0)}, []string{"z-first", "exact"}},
		{"wrapped-seam", AnalysisGridConfig{Width: 10, Height: 1, Resolution: 1, WrapX: true}, 4, []SettlementCandidate{settleCandidate("first", 9, 0, 100, true, 0), settleCandidate("close", 1, 0, 99, true, 0), settleCandidate("far", 5, 0, 98, true, 0)}, []string{"first", "far"}},
		{"diagonal", AnalysisGridConfig{Width: 10, Height: 10, Resolution: 1}, 5, []SettlementCandidate{settleCandidate("first", 0, 0, 100, true, 0), settleCandidate("exact", 3, 4, 99, true, 0)}, []string{"first", "exact"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := SelectSettlementTargets(context.Background(), tc.config, tc.candidates, SettlementPolicy{MinimumDistance: tc.distance})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, target := range result.Targets {
				got = append(got, target.ID)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("spacing=%v want %v", got, tc.want)
			}
		})
	}
}
func TestSettlementSelectionUnknownAndInvalidData(t *testing.T) {
	config := AnalysisGridConfig{Width: 3, Height: 1, Resolution: 1}
	candidates := []SettlementCandidate{settleCandidate("unknown-score", 0, 0, 100, true, 0), settleCandidate("unknown-region", 1, 0, 100, true, 0), settleCandidate("blocked", 2, 0, 100, true, 0)}
	candidates[0].Value = nil
	candidates[1].ContinentID = nil
	candidates[2].CanSettle = false
	result, err := SelectSettlementTargets(context.Background(), config, candidates, SettlementPolicy{})
	if err != nil || len(result.Targets) != 0 || result.SkippedUnknown != 2 {
		t.Fatalf("unknown observations=%+v %v", result, err)
	}
	for _, change := range []func(*SettlementCandidate){func(c *SettlementCandidate) { c.X = 3 }, func(c *SettlementCandidate) { c.ID = "" }, func(c *SettlementCandidate) { c.Value = settlementValue(math.NaN()) }, func(c *SettlementCandidate) { c.ContinentID = settlementContinent(-1) }} {
		candidate := settleCandidate("valid", 0, 0, 100, true, 0)
		change(&candidate)
		if _, err := SelectSettlementTargets(context.Background(), config, []SettlementCandidate{candidate}, SettlementPolicy{}); err == nil {
			t.Fatal("invalid settlement candidate accepted")
		}
	}
	for _, policy := range []SettlementPolicy{{MinimumDistance: -1}, {MinimumDistance: math.MaxInt32 + 1}} {
		if _, err := SelectSettlementTargets(context.Background(), config, nil, policy); err == nil {
			t.Fatal("invalid settlement policy accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SelectSettlementTargets(ctx, config, nil, SettlementPolicy{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation=%v", err)
	}
}
