package retail

import (
	"context"
	"math"
	"reflect"
	"sort"
	"strconv"
	"testing"
)

// Slow, intentionally direct source-style retention scanner. This is a spacing
// compatibility reference, not an independently executed retail-game oracle.
func settlementSpacingReference(config AnalysisGridConfig, candidates []SettlementCandidate, policy SettlementPolicy) []SettlementTarget {
	var sorted []SettlementTarget
	for _, candidate := range candidates {
		if candidate.CanSettle && candidate.Value != nil && candidate.ContinentID != nil && *candidate.Value > float64(policy.MinimumScore) && (candidate.Land || policy.Water) {
			sorted = append(sorted, SettlementTarget{ID: candidate.ID, X: candidate.X, Y: candidate.Y, Value: *candidate.Value, Land: candidate.Land, ContinentID: *candidate.ContinentID})
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Value > sorted[j].Value })
	counts := map[[2]int]int{}
	var kept []SettlementTarget
	for _, candidate := range sorted {
		kind := 0
		if candidate.Land {
			kind = 1
		}
		region := [2]int{kind, candidate.ContinentID}
		if counts[region] >= 25 {
			continue
		}
		close := false
		for _, previous := range kept {
			dx, dy := candidate.X-previous.X, candidate.Y-previous.Y
			if dx < 0 {
				dx = -dx
			}
			if dy < 0 {
				dy = -dy
			}
			if config.WrapX && config.Width-dx < dx {
				dx = config.Width - dx
			}
			if config.WrapY && config.Height-dy < dy {
				dy = config.Height - dy
			}
			if int64(dx)*int64(dx)+int64(dy)*int64(dy) < policy.MinimumDistance*policy.MinimumDistance {
				close = true
				break
			}
		}
		if close {
			continue
		}
		if counts[region] == 0 {
			candidate.Value += 2
		}
		counts[region]++
		kept = append(kept, candidate)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Value > kept[j].Value })
	return kept
}
func TestSettlementSelectionSpatialIndexMatchesDirectSpacing(t *testing.T) {
	// Especially cover partial final buckets and tiny wrapped axes; naive modulo
	// bucket neighborhoods miss the penultimate bucket across those seams.
	for _, wrap := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		for width := 1; width <= 17; width++ {
			for height := 1; height <= 7; height++ {
				for distance := int64(0); distance <= 8; distance++ {
					config := AnalysisGridConfig{Width: width, Height: height, Resolution: 1, WrapX: wrap[0], WrapY: wrap[1]}
					var candidates []SettlementCandidate
					for x := 0; x < width; x++ {
						for y := 0; y < height; y++ {
							candidates = append(candidates, settleCandidate(strconv.Itoa(x)+","+strconv.Itoa(y), x, y, float64(1000-(x*17+y*29)%40), (x+y)%3 != 0, (x+y)%4))
						}
					}
					policy := SettlementPolicy{MinimumDistance: distance, Water: true}
					result, err := SelectSettlementTargets(context.Background(), config, candidates, policy)
					if err != nil {
						t.Fatal(err)
					}
					want := settlementSpacingReference(config, candidates, policy)
					if !reflect.DeepEqual(result.Targets, want) {
						t.Fatalf("spatial index differs at %dx%d wrap%v distance%d: got%+v want%+v", width, height, wrap, distance, result.Targets, want)
					}
				}
			}
		}
	}
}
func TestSettlementSelectionHugeCandidateWorkIsBounded(t *testing.T) {
	config := AnalysisGridConfig{Width: 100, Height: 100, Resolution: 1, WrapX: true, WrapY: true}
	var candidates []SettlementCandidate
	for x := 0; x < 100; x++ {
		for y := 0; y < 100; y++ {
			index := x*100 + y
			candidates = append(candidates, settleCandidate(strconv.Itoa(index), x, y, 1000, true, index))
		}
	}
	result, err := SelectSettlementTargets(context.Background(), config, candidates, SettlementPolicy{MinimumDistance: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Targets) == 0 || result.DistanceChecks > len(candidates)*64 {
		t.Fatalf("unbounded spacing work:kept=%d checks=%d", len(result.Targets), result.DistanceChecks)
	}
	t.Logf("10000 candidates:kept=%d exact distance checks=%d", len(result.Targets), result.DistanceChecks)
}
func TestSettlementSelectionExtremePublicGeometryDoesNotOverflow(t *testing.T) {
	config := AnalysisGridConfig{Width: math.MaxInt, Height: 1, Resolution: math.MaxInt}
	result, err := SelectSettlementTargets(context.Background(), config, []SettlementCandidate{settleCandidate("first", math.MaxInt-1, 0, 100, true, 0), settleCandidate("next", math.MaxInt-2, 0, 99, true, 1)}, SettlementPolicy{MinimumDistance: math.MaxInt32})
	if err != nil || len(result.Targets) != 1 {
		t.Fatalf("extreme spacing=%+v %v", result, err)
	}
}
