package retail

import (
	"context"
	"fmt"
	"math"
	"strings"
)

type SettlementObservedCell struct {
	ID                     string
	X, Y                   int
	Score                  *int64
	Land, LandKnown, Stale bool
}
type SettlementObservedCity struct {
	ID              string
	X, Y            int
	InfluenceRadius *int
	Stale           bool
}
type SettlementObservation struct {
	Grid   AnalysisGridConfig
	Cells  []SettlementObservedCell
	Cities []SettlementObservedCity
}

// EvaluateSettlementCandidates derives source radius2/squared4 scores and
// city-growth exclusions from authorized facts within an explicit own empire
// area. AI-020 keeps city centers intact, deduplicates tiny wrap footprints and
// rebuilds exclusions rather than retaining invalid rings after known removal.
// This does not produce authoritative eligibility or private source facts.
func EvaluateSettlementCandidates(ctx context.Context, frame SettlementObservation, area *EmpireBounds, minimumDistance int64) ([]SettlementCandidate, error) {
	if ctx == nil {
		return nil, fmt.Errorf("settlement scoring requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, _, err := analysisGridDimensions(frame.Grid); err != nil {
		return nil, err
	}
	if len(frame.Cells) > MaxAnalysisGridCells || len(frame.Cities) > MaxAnalysisGridCells-len(frame.Cells) || minimumDistance < 0 || minimumDistance > math.MaxInt32 {
		return nil, fmt.Errorf("invalid settlement observation/distance")
	}
	if area == nil || !area.initialized {
		return nil, nil
	}
	if area.config.Width != frame.Grid.Width || area.config.Height != frame.Grid.Height || area.config.WrapX != frame.Grid.WrapX || area.config.WrapY != frame.Grid.WrapY {
		return nil, fmt.Errorf("settlement area geometry mismatch")
	}
	validPoint := func(x, y int) bool { return x >= 0 && y >= 0 && x < frame.Grid.Width && y < frame.Grid.Height }
	cells := make(map[[2]int]SettlementObservedCell, len(frame.Cells))
	ids := make(map[string]bool, len(frame.Cells))
	knownLand := make([]AnalysisKnownCell, 0, len(frame.Cells))
	for _, cell := range frame.Cells {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		point := [2]int{cell.X, cell.Y}
		if _, duplicate := cells[point]; duplicate || strings.TrimSpace(cell.ID) == "" || ids[cell.ID] || !validPoint(cell.X, cell.Y) || cell.Score != nil && (*cell.Score < math.MinInt32 || *cell.Score > math.MaxInt32) {
			return nil, fmt.Errorf("invalid settlement score cell")
		}
		ids[cell.ID] = true
		cells[point] = cell
		if cell.LandKnown {
			knownLand = append(knownLand, AnalysisKnownCell{X: cell.X, Y: cell.Y, Land: cell.Land, Stale: cell.Stale})
		}
	}
	cityIDs := make(map[string]bool, len(frame.Cities))
	cityPoints := make(map[[2]int]bool, len(frame.Cities))
	for _, city := range frame.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		point := [2]int{city.X, city.Y}
		if strings.TrimSpace(city.ID) == "" || cityIDs[city.ID] || cityPoints[point] || !validPoint(city.X, city.Y) || city.InfluenceRadius != nil && (*city.InfluenceRadius < 0 || *city.InfluenceRadius > 64) {
			return nil, fmt.Errorf("invalid observed settlement city")
		}
		cityIDs[city.ID] = true
		cityPoints[point] = true
	}
	geography, err := NewObservedGeography(ctx, frame.Grid, knownLand)
	if err != nil {
		return nil, err
	}
	positions, err := area.Cells(ctx)
	if err != nil {
		return nil, err
	}
	var result []SettlementCandidate
	work := 0
	step := func() error {
		work++
		if work > MaxAnalysisGridWork {
			return fmt.Errorf("settlement scoring exceeds work bound")
		}
		return ctx.Err()
	}
	for _, point := range positions {
		if err := step(); err != nil {
			return nil, err
		}
		cell, observed := cells[point]
		if !observed {
			continue
		}
		candidate := SettlementCandidate{ID: cell.ID, X: cell.X, Y: cell.Y, Land: cell.Land, CanSettle: true, BasedOnMemory: cell.Stale}
		if continent, known := geography.Continent(cell.X, cell.Y); known {
			value := continent.ID
			candidate.ContinentID = &value
		}
		penalty, uncertain := false, false
		for _, city := range frame.Cities {
			if err := step(); err != nil {
				return nil, err
			}
			if city.InfluenceRadius == nil {
				// The admitted city-size public policy bounds IntRadius to64. Missing
				// radius within the largest possible exclusion cannot certify a site.
				uncertain = uncertain || settlementWithinRadius(frame.Grid, cell.X, cell.Y, city.X, city.Y, 129)
			} else if settlementCityGrowthExcludes(frame.Grid, cell.X, cell.Y, city) {
				candidate.CanSettle = false
				candidate.BasedOnMemory = candidate.BasedOnMemory || city.Stale
				break
			}
			if settlementWithinRadius(frame.Grid, cell.X, cell.Y, city.X, city.Y, minimumDistance) {
				penalty = true
				candidate.BasedOnMemory = candidate.BasedOnMemory || city.Stale
			}
		}
		if !candidate.CanSettle || uncertain {
			result = append(result, candidate)
			continue
		}
		score := int64(0)
		known := true
		visited := make(map[[2]int]bool, 13)
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				if dx*dx+dy*dy > 4 {
					continue
				}
				if err := step(); err != nil {
					return nil, err
				}
				x, xok := settlementOffset(cell.X, dx, frame.Grid.Width, frame.Grid.WrapX)
				y, yok := settlementOffset(cell.Y, dy, frame.Grid.Height, frame.Grid.WrapY)
				if !xok || !yok {
					candidate.CanSettle = false
					known = false
					continue
				}
				neighbor := [2]int{x, y}
				if visited[neighbor] {
					continue
				}
				visited[neighbor] = true
				fact, exists := cells[neighbor]
				if !exists || fact.Score == nil {
					known = false
					continue
				}
				candidate.BasedOnMemory = candidate.BasedOnMemory || fact.Stale
				score += *fact.Score
				if score < math.MinInt32 || score > math.MaxInt32 {
					return nil, fmt.Errorf("settlement footprint exceeds source integer range")
				}
			}
		}
		if known {
			if penalty {
				score /= 2
			}
			value := float64(score)
			candidate.Value = &value
		}
		result = append(result, candidate)
	}
	return result, nil
}

// SettlementExcludedByCurrentCity is the observer-relative city-growth
// invalidation test (AI-001/020). False does not certify eligibility: stale or
// hidden cities and missing radii cannot prove a new exclusion. A current city
// at the target also independently satisfies Get_Invalid's HasCity branch.
func SettlementExcludedByCurrentCity(frame SettlementObservation, x, y int) bool {
	for _, city := range frame.Cities {
		if !city.Stale && ((city.X == x && city.Y == y) || settlementCityGrowthExcludes(frame.Grid, x, y, city)) {
			return true
		}
	}
	return false
}

func settlementCityGrowthExcludes(grid AnalysisGridConfig, x, y int, city SettlementObservedCity) bool {
	return city.InfluenceRadius != nil && settlementWithinRadius(grid, x, y, city.X, city.Y, 2*int64(*city.InfluenceRadius)+1)
}

func settlementWithinRadius(config AnalysisGridConfig, ax, ay, bx, by int, radius int64) bool {
	dx := settlementAxisDistance(ax, bx, config.Width, config.WrapX)
	if dx > radius {
		return false
	}
	dy := settlementAxisDistance(ay, by, config.Height, config.WrapY)
	if dy > radius {
		return false
	}
	return dx*dx+dy*dy <= radius*radius
}
func settlementOffset(center, offset, size int, wrap bool) (int, bool) {
	if !wrap {
		if offset < 0 && center < -offset || offset > 0 && offset > size-1-center {
			return 0, false
		}
		return center + offset, true
	}
	delta := offset % size
	if delta < 0 {
		if center < -delta {
			return size - (-delta - center), true
		}
		return center + delta, true
	}
	if center >= size-delta {
		return center - (size - delta), true
	}
	return center + delta, true
}
