package retail

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
)

const SettlementTargetsPerContinent = 25

type SettlementCandidate struct {
	ID            string
	X, Y          int
	Value         *float64
	Land          bool
	ContinentID   *int
	CanSettle     bool
	BasedOnMemory bool
}
type SettlementPolicy struct {
	MinimumScore, MinimumDistance int64
	Water                         bool
}
type SettlementTarget struct {
	ID            string
	X, Y          int
	Value         float64
	Land          bool
	ContinentID   int
	BasedOnMemory bool
}
type SettlementSelection struct {
	Targets                        []SettlementTarget
	SkippedUnknown, DistanceChecks int
}
type settlementRegion struct {
	land bool
	id   int
}

// SelectSettlementTargets ports GetSettleTargets's ranking/filtering stage.
// AI-020 fixes empty/end iterator dereferences, first-target counting and the
// bonus's target. Scoring, eligibility and observer bounding-area production are
// separate contracts; nil score/region never invokes a hidden-world fallback.
func SelectSettlementTargets(ctx context.Context, config AnalysisGridConfig, candidates []SettlementCandidate, policy SettlementPolicy) (SettlementSelection, error) {
	if ctx == nil {
		return SettlementSelection{}, fmt.Errorf("settlement selection requires context")
	}
	if err := ctx.Err(); err != nil {
		return SettlementSelection{}, err
	}
	if _, _, err := analysisGridDimensions(config); err != nil {
		return SettlementSelection{}, err
	}
	if len(candidates) > MaxAnalysisGridCells || policy.MinimumDistance < 0 || policy.MinimumDistance > math.MaxInt32 || policy.MinimumScore < math.MinInt32 || policy.MinimumScore > math.MaxInt32 {
		return SettlementSelection{}, fmt.Errorf("invalid settlement policy/size")
	}
	var result SettlementSelection
	targets := make([]SettlementTarget, 0, len(candidates))
	ids := make(map[string]bool, len(candidates))
	positions := make(map[[2]int]bool, len(candidates))
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return SettlementSelection{}, err
		}
		point := [2]int{candidate.X, candidate.Y}
		if strings.TrimSpace(candidate.ID) == "" || ids[candidate.ID] || positions[point] || candidate.X < 0 || candidate.Y < 0 || candidate.X >= config.Width || candidate.Y >= config.Height || candidate.Value != nil && (!finite(*candidate.Value) || *candidate.Value < math.MinInt32 || *candidate.Value > math.MaxInt32) || candidate.ContinentID != nil && *candidate.ContinentID < 0 {
			return SettlementSelection{}, fmt.Errorf("invalid/duplicate settlement candidate")
		}
		ids[candidate.ID] = true
		positions[point] = true
		if !candidate.CanSettle || !candidate.Land && !policy.Water {
			continue
		}
		if candidate.Value == nil {
			result.SkippedUnknown++
			continue
		}
		if *candidate.Value <= float64(policy.MinimumScore) {
			continue
		}
		if candidate.ContinentID == nil {
			result.SkippedUnknown++
			continue
		}
		targets = append(targets, SettlementTarget{ID: candidate.ID, X: candidate.X, Y: candidate.Y, Value: *candidate.Value, Land: candidate.Land, ContinentID: *candidate.ContinentID, BasedOnMemory: candidate.BasedOnMemory})
	}
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].Value > targets[j].Value })
	counts := make(map[settlementRegion]int)
	spacing := settlementSpacing{config: config, distance: policy.MinimumDistance}
	if policy.MinimumDistance > 0 {
		spacing.buckets = make(map[[2]int64][]SettlementTarget)
	}
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return SettlementSelection{}, err
		}
		region := settlementRegion{target.Land, target.ContinentID}
		if counts[region] >= SettlementTargetsPerContinent {
			continue
		}
		allowed, checks := spacing.accepts(target)
		result.DistanceChecks += checks
		if result.DistanceChecks > MaxAnalysisGridWork {
			return SettlementSelection{}, fmt.Errorf("settlement spacing exceeds work bound")
		}
		if !allowed {
			continue
		}
		if counts[region] == 0 {
			target.Value += 2
		}
		counts[region]++
		result.Targets = append(result.Targets, target)
		spacing.add(target)
	}
	if err := ctx.Err(); err != nil {
		return SettlementSelection{}, err
	}
	sort.SliceStable(result.Targets, func(i, j int) bool { return result.Targets[i].Value > result.Targets[j].Value })
	if err := ctx.Err(); err != nil {
		return SettlementSelection{}, err
	}
	return result, nil
}

type settlementSpacing struct {
	config   AnalysisGridConfig
	distance int64
	buckets  map[[2]int64][]SettlementTarget
}

func settlementAxisDistance(a, b, size int, wrap bool) int64 {
	difference := int64(a) - int64(b)
	if difference < 0 {
		difference = -difference
	}
	if wrap {
		difference = min(difference, int64(size)-difference)
	}
	return difference
}
func (s *settlementSpacing) tooClose(a, b SettlementTarget) bool {
	dx := settlementAxisDistance(a.X, b.X, s.config.Width, s.config.WrapX)
	if dx >= s.distance {
		return false
	}
	dy := settlementAxisDistance(a.Y, b.Y, s.config.Height, s.config.WrapY)
	if dy >= s.distance {
		return false
	}
	// Inputs are bounded to source sint32 distances. After the early axis gates,
	// both squares and their sum fit int64, even at the maximum admitted radius.
	return dx*dx+dy*dy < s.distance*s.distance
}
func (s *settlementSpacing) accepts(target SettlementTarget) (bool, int) {
	if s.distance == 0 {
		return true, 0
	}
	xbins, nx := settlementAxisBuckets(int64(target.X), int64(s.config.Width), s.distance, s.config.WrapX)
	ybins, ny := settlementAxisBuckets(int64(target.Y), int64(s.config.Height), s.distance, s.config.WrapY)
	checks := 0
	for xi := 0; xi < nx; xi++ {
		for yi := 0; yi < ny; yi++ {
			for _, previous := range s.buckets[[2]int64{xbins[xi], ybins[yi]}] {
				checks++
				if s.tooClose(target, previous) {
					return false, checks
				}
			}
		}
	}
	return true, checks
}
func (s *settlementSpacing) add(target SettlementTarget) {
	if s.distance == 0 {
		return
	}
	key := [2]int64{int64(target.X) / s.distance, int64(target.Y) / s.distance}
	s.buckets[key] = append(s.buckets[key], target)
}

// A distance-sized bucket index avoids all-retained-target scans. Split the
// exact +/- (distance-1) integer interval at public wrap seams; this handles a
// partial final bucket (naive modulo bucket neighbors miss that seam case).
func settlementAxisBuckets(position, size, distance int64, wrap bool) ([8]int64, int) {
	var bins [8]int64
	count := 0
	add := func(value int64) {
		for i := 0; i < count; i++ {
			if bins[i] == value {
				return
			}
		}
		bins[count] = value
		count++
	}
	addRange := func(low, high int64) {
		for bucket := low / distance; bucket <= high/distance; bucket++ {
			add(bucket)
		}
	}
	if distance >= size {
		add(0)
		return bins, count
	}
	radius := distance - 1
	low := max(int64(0), position-radius)
	high := position + min(radius, size-1-position)
	addRange(low, high)
	if wrap && position < radius {
		addRange(size-(radius-position), size-1)
	}
	if wrap && size-1-position < radius {
		addRange(0, radius-(size-1-position)-1)
	}
	return bins, count
}
