package retail

import (
	"container/heap"
	"context"
	"fmt"
	"sort"
	"strings"
)

const MaxPublicWorksCandidates = 1 << 20

type PublicWorksGoal struct {
	TileID, ImprovementID string
	Utility               float64
	Cost                  int64
}
type PublicWorksPlan struct {
	Goals []PublicWorksGoal
	Spent int64
}
type rankedPublicWorksGoal struct {
	goal    PublicWorksGoal
	ordinal int
}

func betterPublicWorks(a, b rankedPublicWorksGoal) bool {
	return a.goal.Utility > b.goal.Utility || a.goal.Utility == b.goal.Utility && a.ordinal < b.ordinal
}

// The root is the WORST retained item; birth ordinal gives portable deterministic
// ties instead of depending on a particular C++ library's unstable partial_sort.
type publicWorksHeap []rankedPublicWorksGoal

func (h publicWorksHeap) Len() int           { return len(h) }
func (h publicWorksHeap) Less(a, b int) bool { return betterPublicWorks(h[b], h[a]) }
func (h publicWorksHeap) Swap(a, b int)      { h[a], h[b] = h[b], h[a] }
func (h *publicWorksHeap) Push(value any)    { *h = append(*h, value.(rankedPublicWorksGoal)) }
func (h *publicWorksHeap) Pop() any {
	old := *h
	value := old[len(old)-1]
	*h = old[:len(old)-1]
	return value
}

// SelectPublicWorks ports PlaceTileImprovements's top-evaluation and strict
// spending prefix only. Goals are proposals/reservations, never resource debits
// or accepted-body evidence. All mechanics remain ordinary command authority.
func SelectPublicWorks(ctx context.Context, goals []PublicWorksGoal, materials, reserve int64, maxEval int) (PublicWorksPlan, error) {
	if ctx == nil {
		return PublicWorksPlan{}, fmt.Errorf("public works requires context")
	}
	if err := ctx.Err(); err != nil {
		return PublicWorksPlan{}, err
	}
	if len(goals) > MaxPublicWorksCandidates || materials < 0 || reserve < 0 || maxEval < 0 {
		return PublicWorksPlan{}, fmt.Errorf("invalid public works bounds/budget")
	}
	count := min(maxEval, len(goals))
	selected := make(publicWorksHeap, 0, count)
	for ordinal, goal := range goals {
		if err := ctx.Err(); err != nil {
			return PublicWorksPlan{}, err
		}
		if strings.TrimSpace(goal.TileID) == "" || strings.TrimSpace(goal.ImprovementID) == "" || !finite(goal.Utility) || goal.Cost < 0 {
			return PublicWorksPlan{}, fmt.Errorf("invalid public works candidate")
		}
		if count == 0 {
			continue
		}
		entry := rankedPublicWorksGoal{goal: goal, ordinal: ordinal}
		if len(selected) < count {
			heap.Push(&selected, entry)
		} else if betterPublicWorks(entry, selected[0]) {
			selected[0] = entry
			heap.Fix(&selected, 0)
		}
	}
	sort.Slice(selected, func(a, b int) bool { return betterPublicWorks(selected[a], selected[b]) })
	available, err := checkedGovernorSubtract(materials, reserve)
	if err != nil {
		return PublicWorksPlan{}, err
	}
	result := PublicWorksPlan{Goals: []PublicWorksGoal{}}
	for _, entry := range selected {
		if err := ctx.Err(); err != nil {
			return PublicWorksPlan{}, err
		}
		spent, err := checkedGovernorAdd(result.Spent, entry.goal.Cost)
		if err != nil {
			return PublicWorksPlan{}, err
		}
		if spent >= available {
			break
		} // Native strictly <, FIRST unaffordable stops.
		result.Goals = append(result.Goals, entry.goal)
		result.Spent = spent
	}
	return result, nil
}

type ImprovementYieldBonus struct{ Food, Production, Gold int64 }
type ImprovementRecord struct {
	ID    string
	Class uint32
	// Road, LandDetector, OceanDetector, Structure1 or Structure2 classes do
	// not restrict resource-class replacement, but ALL existing bonuses count.
	Auxiliary, CanCreate bool
	Effect               *ImprovementYieldBonus // nil is explicit no terrain effect, not unknown
}
type YieldImprovementChoice struct{ Food, Production, Gold string }

func SelectYieldImprovements(ctx context.Context, city bool, current, candidates []ImprovementRecord) (YieldImprovementChoice, error) {
	var result YieldImprovementChoice
	if ctx == nil {
		return result, fmt.Errorf("tile improvements require context")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if len(current) > MaxPublicWorksCandidates || len(candidates) > MaxPublicWorksCandidates-len(current) {
		return result, fmt.Errorf("tile improvement catalog exceeds bound")
	}
	if city {
		return result, nil
	}
	var classes uint32
	var food, production, gold int64
	for _, old := range current {
		if err := ctx.Err(); err != nil {
			return YieldImprovementChoice{}, err
		}
		if strings.TrimSpace(old.ID) == "" {
			return YieldImprovementChoice{}, fmt.Errorf("existing improvement lacks identity")
		}
		if old.Effect == nil {
			continue
		}
		if !old.Auxiliary {
			classes |= old.Class
		}
		food = max(food, old.Effect.Food)
		production = max(production, old.Effect.Production)
		gold = max(gold, old.Effect.Gold)
	}
	seen := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return YieldImprovementChoice{}, err
		}
		if strings.TrimSpace(candidate.ID) == "" || seen[candidate.ID] {
			return YieldImprovementChoice{}, fmt.Errorf("invalid/duplicate improvement DB record")
		}
		seen[candidate.ID] = true
		if !candidate.CanCreate || classes != 0 && candidate.Class&classes == 0 || candidate.Effect == nil {
			continue
		}
		effect := candidate.Effect
		if effect.Food > food {
			food = effect.Food
			result.Food = candidate.ID
		}
		if effect.Production > production {
			production = effect.Production
			result.Production = candidate.ID
		}
		if effect.Gold > gold {
			gold = effect.Gold
			result.Gold = candidate.ID
		}
	}
	return result, nil
}

type TileImprovementPolicy struct{ Growth, SmallCityGrowth, Production, LargeCityProduction, Good float64 }
type ImprovementOffer struct {
	ID        string
	CanCreate bool
}
type TileImprovementFacts struct {
	Terrain                                                 string // normal/dead/glacier/swamp/tundra/desert: explicitly observed
	TerrainFoodRank, TerrainProductionRank, TerrainGoldRank float64
	GrowthRank, ProductionRank, CommerceRank                float64
	HasGood                                                 bool
	Best                                                    YieldImprovementChoice
	TerraformPlainsID                                       string
	TerraformHills, TerraformGrassland                      ImprovementOffer
}
type TileImprovementChoice struct {
	ID      string
	Utility float64
}

// SelectTileImprovement ports FindBestTileImprovement's branch/getter chronology.
// Ratios/ranks must come from authorized observations, not hidden world averages.
// This selector cannot authorize terraform or manufacture an absent DB choice.
func SelectTileImprovement(f TileImprovementFacts, p TileImprovementPolicy) (TileImprovementChoice, error) {
	switch f.Terrain {
	case "normal", "dead", "glacier", "swamp", "tundra", "desert":
	default:
		return TileImprovementChoice{}, fmt.Errorf("unknown observed tile terrain category")
	}
	if !finite(f.TerrainFoodRank, f.TerrainProductionRank, f.TerrainGoldRank, f.GrowthRank, f.ProductionRank, f.CommerceRank, p.Growth, p.SmallCityGrowth, p.Production, p.LargeCityProduction, p.Good) {
		return TileImprovementChoice{}, fmt.Errorf("nonfinite tile improvement facts/policy")
	}
	result := TileImprovementChoice{}
	switch {
	case f.Terrain == "dead":
		result.ID = f.TerraformPlainsID
		result.Utility = 9999
	case f.TerrainFoodRank > .2 && f.TerrainProductionRank < 1:
		if f.Best.Food == "" {
			return result, nil
		}
		result.ID = f.Best.Food
		result.Utility = p.Growth * f.TerrainFoodRank
		if f.GrowthRank < .2 {
			result.Utility += p.SmallCityGrowth * (1 - f.GrowthRank)
		}
		if f.HasGood {
			result.Utility += p.Good
		}
	case f.TerrainProductionRank > .2:
		if f.Best.Production == "" {
			return result, nil
		}
		result.ID = f.Best.Production
		result.Utility = p.Production * f.TerrainProductionRank
		if f.ProductionRank > .8 {
			result.Utility += p.LargeCityProduction * f.ProductionRank
		}
		if f.HasGood {
			result.Utility += p.Good
		}
	case f.CommerceRank > .4:
		if f.Best.Gold == "" {
			return result, nil
		}
		result.ID = f.Best.Gold
		result.Utility = p.Production * f.TerrainGoldRank
		if f.ProductionRank > .8 {
			result.Utility += p.LargeCityProduction * f.ProductionRank
		}
		if f.HasGood {
			result.Utility += p.Good
		}
	case !f.HasGood:
		switch f.Terrain {
		case "glacier", "swamp", "tundra":
			if f.TerraformHills.CanCreate {
				result.ID = f.TerraformHills.ID
				result.Utility = p.Production * (1 - f.ProductionRank)
			}
		case "desert":
			if f.TerraformGrassland.CanCreate {
				result.ID = f.TerraformGrassland.ID
				result.Utility = p.Growth * (1 - f.GrowthRank)
			}
		}
	}
	if !finite(result.Utility) {
		return TileImprovementChoice{}, fmt.Errorf("tile improvement utility overflow")
	}
	if result.ID == "" {
		return TileImprovementChoice{}, nil
	}
	if strings.TrimSpace(result.ID) == "" {
		return TileImprovementChoice{}, fmt.Errorf("invalid chosen tile improvement identity")
	}
	return result, nil
}

type RoadNeighbor struct {
	ID              string
	Continent       int64
	SquaredDistance int64
}

// SelectRoadNeighbor corrects AI-017, preserving source roster order on ties.
// Inputs are explicit authorized same-geometry distances/continents, not a scan
// of hidden canonical map cells or an inference of unknown connectivity.
func SelectRoadNeighbor(ctx context.Context, origin string, continent int64, neighbors []RoadNeighbor) (string, error) {
	if ctx == nil {
		return "", fmt.Errorf("road neighbors require context")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(origin) == "" || len(neighbors) > MaxPublicWorksCandidates {
		return "", fmt.Errorf("invalid road city/roster")
	}
	best := ""
	var distance int64
	seen := make(map[string]bool, len(neighbors))
	for _, neighbor := range neighbors {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if strings.TrimSpace(neighbor.ID) == "" || seen[neighbor.ID] || neighbor.SquaredDistance < 0 {
			return "", fmt.Errorf("invalid road neighbor/distance")
		}
		seen[neighbor.ID] = true
		if neighbor.ID == origin || neighbor.Continent != continent {
			continue
		}
		if best == "" || neighbor.SquaredDistance < distance {
			best = neighbor.ID
			distance = neighbor.SquaredDistance
		}
	}
	return best, nil
}

type RoadPathPoint struct{ TileID, RoadID string }

// Deliberately uncosted: a later actual terrain/ordinary-cost producer must
// supply a PublicWorksGoal. An absent road cost is never implicit free PW.
type UncostedPublicWorksGoal struct {
	TileID, ImprovementID string
	Utility               float64
}

func RoadImprovementGoals(ctx context.Context, path []RoadPathPoint, threatRank, roadBonus float64) ([]UncostedPublicWorksGoal, error) {
	if ctx == nil {
		return nil, fmt.Errorf("road path requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(path) > MaxPublicWorksCandidates || !finite(threatRank, roadBonus, threatRank*roadBonus) {
		return nil, fmt.Errorf("invalid road path/priority")
	}
	goals := []UncostedPublicWorksGoal{}
	for n, point := range path {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if strings.TrimSpace(point.TileID) == "" {
			return nil, fmt.Errorf("road path lacks observed cell")
		}
		if n == 0 || n == len(path)-1 || point.RoadID == "" {
			continue
		}
		if strings.TrimSpace(point.RoadID) == "" {
			return nil, fmt.Errorf("road path has invalid improvement identity")
		}
		goals = append(goals, UncostedPublicWorksGoal{TileID: point.TileID, ImprovementID: point.RoadID, Utility: threatRank * roadBonus})
	}
	return goals, nil
}
