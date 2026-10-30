package ai

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Centers are observation-history lower bounds, never claims of a complete
// foreign city roster. Source AI-001 replaces omniscient empire rectangles.
type SchedulerForeignCenter struct {
	Estimated bool                          `json:"estimated"`
	Complete  bool                          `json:"complete"`
	PlayerID  string                        `json:"player_id"`
	Bounds    retail.EmpireBoundsCheckpoint `json:"bounds"`
}
type schedulerRuntimeMap struct {
	model   *retail.ObserverAnalysis
	choke   map[[2]int]bool
	centers []SchedulerForeignCenter
	grid    retail.AnalysisGridConfig
}

func observeSchedulerRuntimeMap(ctx context.Context, in ControllerInput, previous []SchedulerForeignCenter) (schedulerRuntimeMap, bool, error) {
	var zero schedulerRuntimeMap
	p := in.Projection
	if err := validateOwnedTransportInput(ctx, in); err != nil {
		return zero, false, err
	}
	if p.Contract == nil || p.Contract.Version != 2 || p.Diplomacy == nil || p.Diplomacy.OwnWars == nil || !p.Diplomacy.OwnWars.Complete {
		return zero, false, nil
	}
	// Until native numeric directed regard is supplied, do not label missing
	// contact/hostile strength zero, even when no enemy unit was detected.
	if p.Rules.WarHistoryVersion != rules.OriginalWarHistoryVersion || p.Diplomacy.OwnWars.Version != rules.OriginalWarHistoryVersion {
		return zero, false, fmt.Errorf("unbound scheduler own-war observations")
	}
	if len(p.Diplomacy.Relations) != 0 || len(p.Diplomacy.OwnWars.Wars) != 0 {
		return zero, false, nil
	}
	choke, known, err := observeSchedulerChokes(ctx, p)
	if err != nil || !known {
		return zero, false, err
	}
	forces, err := ObserveAnalysisForces(ctx, p, 1)
	if err != nil {
		return zero, false, err
	}
	input := retail.AnalysisObservation{ViewerID: p.ViewerPlayerID, Grid: forces.Grid, Forces: forces.Forces}
	actors := make(map[string]bool)
	for _, a := range p.Players {
		if actors[a.ID] || a.ID == "" {
			return zero, false, fmt.Errorf("invalid scheduler public actor roster")
		}
		actors[a.ID] = true
		self := a.ID == p.ViewerPlayerID
		input.Relations = append(input.Relations, retail.AnalysisRelation{PlayerID: a.ID, Allied: self, Neutral: true})
	}
	// Missing own native asset values must not silently become zero allied value.
	for _, c := range p.Cities {
		if c.OwnerID == p.ViewerPlayerID {
			return zero, false, nil
		}
	}
	model, err := retail.NewObserverAnalysis(ctx, input)
	if err != nil {
		return zero, false, err
	}
	bounds := make(map[string]*retail.EmpireBounds)
	for _, c := range previous {
		if !actors[c.PlayerID] || c.PlayerID == p.ViewerPlayerID || bounds[c.PlayerID] != nil {
			return zero, false, fmt.Errorf("foreign center history identity changed")
		}
		b, err := retail.RestoreEmpireBounds(c.Bounds)
		if err != nil {
			return zero, false, err
		}
		bounds[c.PlayerID] = b
	}
	tiles := make(map[string][2]int, len(p.Tiles))
	for _, t := range p.Tiles {
		x, _ := observerCoordinate(t.X, p.World.MinX, p.World.Width)
		y, _ := observerCoordinate(t.Y, p.World.MinY, p.World.Height)
		tiles[t.ID] = [2]int{x, y}
	}
	for _, c := range p.Cities {
		if err := ctx.Err(); err != nil {
			return zero, false, err
		}
		if c.OwnerID == p.ViewerPlayerID {
			continue
		}
		point, known := tiles[c.TileID]
		if !known || !actors[c.OwnerID] || c.Population < 1 || p.Rules.CityTerritory == nil {
			continue
		}
		radius := int64(p.Rules.CityTerritory.SizeForPopulation(c.Population).IntRadius)
		if radius%2 != 0 {
			radius++
		}
		next, err := retail.NewEmpireBounds(forces.Grid, point[0], point[1], radius)
		if err != nil {
			return zero, false, err
		}
		if old := bounds[c.OwnerID]; old != nil {
			next, err = old.Union(next)
			if err != nil {
				return zero, false, err
			}
		}
		bounds[c.OwnerID] = next
	}
	centers := make([]SchedulerForeignCenter, 0, len(bounds))
	for id, b := range bounds {
		centers = append(centers, SchedulerForeignCenter{PlayerID: id, Bounds: b.Checkpoint(), Estimated: true, Complete: false})
	}
	sort.Slice(centers, func(i, j int) bool { return centers[i].PlayerID < centers[j].PlayerID })
	return schedulerRuntimeMap{model: model, choke: choke, centers: centers, grid: forces.Grid}, true, nil
}
func schedulerSquared(grid retail.AnalysisGridConfig, a, b [2]int) float64 {
	dx, dy := math.Abs(float64(a[0]-b[0])), math.Abs(float64(a[1]-b[1]))
	if grid.WrapX {
		dx = math.Min(dx, float64(grid.Width)-dx)
	}
	if grid.WrapY {
		dy = math.Min(dy, float64(grid.Height)-dy)
	}
	return dx*dx + dy*dy
}
func (m schedulerRuntimeMap) priority(ctx context.Context, goal OriginalGoalPolicy, budget int, site retail.SettlementTarget, history SettlementEventMemory) (retail.Utility, bool, error) {
	if err := ctx.Err(); err != nil {
		return retail.BadUtility, false, err
	}
	point := [2]int{site.X, site.Y}
	values, known := m.model.At(point[0], point[1])
	if !known {
		return retail.BadUtility, false, nil
	}
	maximum := m.model.Maxima()
	weights := goal.PriorityWeights(retail.Utility(budget))
	if values.ValueIncomplete || maximum.ValueIncomplete {
		return retail.BadUtility, false, nil
	}
	facts := retail.PriorityFacts{CanUseSea: true, TargetWater: !site.Land, Threat: int32(values.Threat), MaxThreat: int32(maximum.Threat), EnemyValue: float64(values.EnemyValue), MaxEnemyValue: float64(maximum.EnemyValue), AlliedValue: float64(values.AlliedValue), MaxAlliedValue: float64(maximum.AlliedValue), Power: float64(values.Power), MaxPower: float64(maximum.Power), ChokePoint: m.choke[point], Settlement: true, SettlementValue: retail.Utility(site.Value)}
	if weights.DistanceHome != 0 {
		b, err := retail.RestoreEmpireBounds(history.State.Bounds)
		if err != nil {
			return retail.BadUtility, false, err
		}
		x, y, ok := b.Center()
		if !ok {
			return retail.BadUtility, false, nil
		}
		facts.HomeSquaredDistance = schedulerSquared(m.grid, point, [2]int{x, y})
	}
	if weights.DistanceEnemy != 0 {
		best := math.Inf(1)
		for _, c := range m.centers {
			b, err := retail.RestoreEmpireBounds(c.Bounds)
			if err != nil {
				return retail.BadUtility, false, err
			}
			x, y, known := b.Center()
			if known {
				best = math.Min(best, schedulerSquared(m.grid, point, [2]int{x, y}))
			}
		}
		if math.IsInf(best, 1) {
			return retail.BadUtility, false, nil
		}
		facts.EnemySquaredDistance = best
	}
	value, err := retail.RawPriority(weights, facts)
	return value, err == nil, err
}
