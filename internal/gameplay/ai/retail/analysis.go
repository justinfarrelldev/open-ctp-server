package retail

import (
	"context"
	"fmt"
	"math"
	"strings"
)

type AnalysisRelation struct {
	PlayerID                 string
	Contact, Allied, Neutral bool
}
type AnalysisForce struct {
	ID, OwnerID           string
	X, Y                  int
	Attack, Ranged, Value int64
	Estimated             bool
}
type AnalysisCityMetrics struct {
	Production, Growth, Commerce int64
	Happiness                    float64
}
type AnalysisCity struct {
	ID, OwnerID string
	X, Y        int
	// Nil is unknown, not zero actual asset value/economics. Foreign metrics are
	// not needed for own-city ranks and cannot influence the own extrema.
	Value       *int64
	Metrics     *AnalysisCityMetrics
	NuclearSafe *bool
}
type AnalysisObservation struct {
	ViewerID  string
	Grid      AnalysisGridConfig
	Relations []AnalysisRelation
	Forces    []AnalysisForce
	Cities    []AnalysisCity
	Routes    []AnalysisTradeRoute
	Weapons   []AnalysisWeapons
}
type AnalysisValues struct {
	Threat, Power, EnemyValue, AlliedValue int64
	// Values can be partial and strengths can be public-type estimates; neither
	// flag licenses treating the model as a hidden actual world census.
	ValueIncomplete, Estimated bool
}
type analysisActor struct {
	relation                    AnalysisRelation
	threat, value               *AnalysisGrid
	valueIncomplete, estimated  bool
	tradeRisk, piracyLoss       *AnalysisGrid
	tradeRiskKnown, piracyKnown bool
}
type ObserverAnalysis struct {
	config                                AnalysisGridConfig
	viewerID                              string
	actors                                []analysisActor
	byActor                               map[string]int
	cities                                []AnalysisCity
	byOwnCity                             map[string]int
	ranks                                 map[string]CityRanks
	ownValuesComplete, ownMetricsComplete bool
	ownTotalValue                         int64
	maxima                                AnalysisValues
	piracyIncome                          map[[2]string]int64
	piracyValuesIncomplete                bool
	weapons                               map[string]AnalysisWeapons
}

// NewObserverAnalysis consumes an explicit authorized observation frame, never
// canonical state. It implements the threat/value and own-rank/conventional-risk
// portion of MapAnalysis. Snapshot producers, continents, settlement, trade and
// strategic-weapon accounting require their separate source-backed contracts.
func NewObserverAnalysis(ctx context.Context, input AnalysisObservation) (*ObserverAnalysis, error) {
	if ctx == nil {
		return nil, fmt.Errorf("observer analysis requires context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.ViewerID) == "" || len(input.Relations) == 0 || len(input.Relations) > 64 || len(input.Forces) > MaxAnalysisGridCells || len(input.Cities) > MaxAnalysisGridCells-len(input.Forces) || len(input.Routes) > MaxAnalysisGridCells-len(input.Forces)-len(input.Cities) {
		return nil, fmt.Errorf("invalid observer analysis identity/size")
	}
	model := &ObserverAnalysis{config: input.Grid, viewerID: input.ViewerID, byActor: make(map[string]int, len(input.Relations)), byOwnCity: make(map[string]int), ownValuesComplete: true, ownMetricsComplete: true}
	for _, relation := range input.Relations {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if strings.TrimSpace(relation.PlayerID) == "" {
			return nil, fmt.Errorf("invalid observed relation")
		}
		if _, exists := model.byActor[relation.PlayerID]; exists {
			return nil, fmt.Errorf("duplicate observed relation")
		}
		model.byActor[relation.PlayerID] = len(model.actors)
		model.actors = append(model.actors, analysisActor{relation: relation})
	}
	own, ok := model.byActor[input.ViewerID]
	if !ok || !model.actors[own].relation.Allied || !model.actors[own].relation.Neutral {
		return nil, fmt.Errorf("observer self relation is unavailable")
	}
	width, height, err := analysisGridDimensions(input.Grid)
	if err != nil {
		return nil, err
	}
	cells := width * height
	// Retained fields plus conservative construction/copy/relaxation scratch
	// allowance are bounded together, before allocating any dense field arrays.
	if cells > MaxAnalysisGridCells/(len(model.actors)*4+3) {
		return nil, fmt.Errorf("observer analysis exceeds total field bound")
	}
	if cells > MaxAnalysisGridWork/(len(model.actors)*16) {
		return nil, fmt.Errorf("observer analysis exceeds total relaxation bound")
	}
	threatSeeds := make([][]AnalysisGridSeed, len(model.actors))
	valueSeeds := make([][]AnalysisGridSeed, len(model.actors))
	forceIDs := make(map[string]bool, len(input.Forces))
	positionValid := func(x, y int) bool { return x >= 0 && y >= 0 && x < input.Grid.Width && y < input.Grid.Height }
	for _, force := range input.Forces {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		actor, ok := model.byActor[force.OwnerID]
		if !ok || strings.TrimSpace(force.ID) == "" || forceIDs[force.ID] || !positionValid(force.X, force.Y) || force.Attack < 0 || force.Ranged < 0 || force.Value < 0 || force.Attack > math.MaxInt32-force.Ranged || force.Ranged > math.MaxInt32 || force.Value > math.MaxInt32 {
			return nil, fmt.Errorf("invalid observed force")
		}
		forceIDs[force.ID] = true
		threatSeeds[actor] = append(threatSeeds[actor], AnalysisGridSeed{X: force.X, Y: force.Y, Value: force.Attack + force.Ranged})
		valueSeeds[actor] = append(valueSeeds[actor], AnalysisGridSeed{X: force.X, Y: force.Y, Value: force.Value})
		model.actors[actor].estimated = model.actors[actor].estimated || force.Estimated
	}
	cityIDs := make(map[string]bool, len(input.Cities))
	for _, city := range input.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		actor, ok := model.byActor[city.OwnerID]
		if !ok || strings.TrimSpace(city.ID) == "" || cityIDs[city.ID] || !positionValid(city.X, city.Y) || city.Value != nil && (*city.Value < 0 || *city.Value > math.MaxInt32) {
			return nil, fmt.Errorf("invalid observed city")
		}
		cityIDs[city.ID] = true
		if city.NuclearSafe != nil {
			safe := *city.NuclearSafe
			city.NuclearSafe = &safe
		}
		if city.Metrics != nil {
			m := *city.Metrics
			if m.Production < 0 || m.Production > math.MaxInt32 || m.Growth < math.MinInt32 || m.Growth > math.MaxInt32 || m.Commerce < 0 || m.Commerce > math.MaxInt32 || !finite(m.Happiness) || m.Happiness < math.MinInt32 || m.Happiness > math.MaxInt32 {
				return nil, fmt.Errorf("invalid observed city metrics")
			}
			city.Metrics = &m
		}
		if city.Value != nil {
			value := *city.Value
			city.Value = &value
			valueSeeds[actor] = append(valueSeeds[actor], AnalysisGridSeed{X: city.X, Y: city.Y, Value: value})
		} else {
			model.actors[actor].valueIncomplete = true
		}
		if city.OwnerID == input.ViewerID {
			if city.Value == nil {
				model.ownValuesComplete = false
			}
			if city.Metrics == nil {
				model.ownMetricsComplete = false
			}
			model.byOwnCity[city.ID] = len(model.cities)
			model.cities = append(model.cities, city)
		}
	}
	if err := model.admitTradeRoutes(ctx, input.Routes, valueSeeds, MaxAnalysisGridCells-len(input.Forces)-len(input.Cities)); err != nil {
		return nil, err
	}
	for actor := range model.actors {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row := &model.actors[actor]
		row.threat, err = NewAnalysisGrid(input.Grid, threatSeeds[actor])
		if err != nil {
			return nil, err
		}
		row.value, err = NewAnalysisGrid(input.Grid, valueSeeds[actor])
		if err != nil {
			return nil, err
		}
		row.threat, err = row.threat.Relax(ctx, 1, .8)
		if err != nil {
			return nil, err
		}
		row.value, err = row.value.Relax(ctx, 1, .8)
		if err != nil {
			return nil, err
		}
	}
	if err := model.admitWeapons(ctx, input.Weapons); err != nil {
		return nil, err
	}
	model.ownTotalValue = model.actors[own].value.Stats().Total
	model.maxima = model.aggregate(0, 0, true)
	if err := model.prepareCityRanks(ctx); err != nil {
		return nil, err
	}
	return model, nil
}
func (m *ObserverAnalysis) aggregate(x, y int, maxima bool) AnalysisValues {
	result := AnalysisValues{ValueIncomplete: m.piracyValuesIncomplete}
	for _, actor := range m.actors {
		relation := actor.relation
		if relation.PlayerID != m.viewerID && !relation.Contact {
			continue
		}
		threat, value := int64(0), int64(0)
		if maxima {
			threat = actor.threat.Stats().Maximum
			value = actor.value.Stats().Maximum
		} else {
			threat, _ = actor.threat.At(x, y)
			value, _ = actor.value.At(x, y)
		}
		if relation.Allied {
			result.Power += threat
			result.AlliedValue += value
		}
		if relation.PlayerID != m.viewerID && !relation.Neutral {
			result.Threat += threat
			result.EnemyValue += value
		}
		result.ValueIncomplete = result.ValueIncomplete || actor.valueIncomplete
		result.Estimated = result.Estimated || actor.estimated
	}
	return result
}
func (m *ObserverAnalysis) At(x, y int) (AnalysisValues, bool) {
	if m == nil || x < 0 || y < 0 || x >= m.config.Width || y >= m.config.Height {
		return AnalysisValues{}, false
	}
	return m.aggregate(x, y, false), true
}
func (m *ObserverAnalysis) Maxima() AnalysisValues {
	if m == nil || len(m.actors) == 0 {
		return AnalysisValues{ValueIncomplete: true}
	}
	return m.maxima
}

// ObservedActorTotals retains the seed totals used by MapAnalysis::TotalThreat
// and TotalValue, not a sum over relaxed cells. Foreign coverage is always an
// estimate: even exact public type values do not prove no unseen units exist.
type ObservedActorTotals struct {
	Threat, Value              int64
	ValueIncomplete, Estimated bool
}

func (m *ObserverAnalysis) ActorTotals(playerID string) (ObservedActorTotals, bool) {
	if m == nil {
		return ObservedActorTotals{}, false
	}
	n, known := m.byActor[playerID]
	if !known {
		return ObservedActorTotals{}, false
	}
	actor := &m.actors[n]
	if playerID != m.viewerID && !actor.relation.Contact {
		return ObservedActorTotals{}, false
	}
	return ObservedActorTotals{Threat: actor.threat.Stats().Total, Value: actor.value.Stats().Total, ValueIncomplete: actor.valueIncomplete || m.piracyValuesIncomplete, Estimated: actor.estimated || playerID != m.viewerID}, true
}

// CityRanks is always own-relative. Equal production/growth/commerce returns0,
// not the source's hidden-global fallback; equal happiness returns1. AI-016 uses
// actual double happiness extrema, avoiding >1 ranks from source int truncation.
func (m *ObserverAnalysis) CityRanks(cityID string) (CityRanks, bool) {
	if m == nil {
		return CityRanks{}, false
	}
	ranks, ok := m.ranks[cityID]
	return ranks, ok
}
func (m *ObserverAnalysis) prepareCityRanks(ctx context.Context) error {
	if !m.ownMetricsComplete || len(m.cities) == 0 {
		return nil
	}
	values := make([][6]float64, len(m.cities))
	var low, high [6]float64
	for index, city := range m.cities {
		if err := ctx.Err(); err != nil {
			return err
		}
		influence := m.aggregate(city.X, city.Y, false)
		metrics := city.Metrics
		values[index] = [6]float64{float64(metrics.Production), float64(metrics.Growth), float64(metrics.Commerce), metrics.Happiness, float64(influence.Threat), float64(influence.Power)}
		if index == 0 {
			low, high = values[index], values[index]
		} else {
			for metric, value := range values[index] {
				low[metric] = min(low[metric], value)
				high[metric] = max(high[metric], value)
			}
		}
	}
	m.ranks = make(map[string]CityRanks, len(m.cities))
	for index, city := range m.cities {
		if err := ctx.Err(); err != nil {
			return err
		}
		var ranks [6]float64
		for metric := 0; metric < 5; metric++ {
			if high[metric] > low[metric] {
				ranks[metric] = (values[index][metric] - low[metric]) / (high[metric] - low[metric])
			}
		}
		if high[3] == low[3] {
			ranks[3] = 1
		}
		if m.maxima.Power > 0 {
			ranks[5] = values[index][5] / float64(m.maxima.Power)
		}
		m.ranks[city.ID] = CityRanks{Production: ranks[0], Growth: ranks[1], Commerce: ranks[2], Happiness: ranks[3], Threat: ranks[4], Power: ranks[5]}
	}
	return nil
}
func (m *ObserverAnalysis) opponentGrid(opponent string) (*AnalysisGrid, bool) {
	if m == nil {
		return nil, false
	}
	index, ok := m.byActor[opponent]
	if !ok || opponent == m.viewerID || !m.actors[index].relation.Contact {
		return nil, false
	}
	return m.actors[index].threat, true
}
func (m *ObserverAnalysis) CityRisk(cityID, opponent string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	index, ok := m.byOwnCity[cityID]
	if !ok {
		return 0, false
	}
	city := m.cities[index]
	own := m.actors[m.byActor[m.viewerID]].threat
	ownThreat, _ := own.At(city.X, city.Y)
	enemyThreat := int64(0)
	if opponent == "" {
		enemyThreat = m.aggregate(city.X, city.Y, false).Threat
	} else {
		grid, ok := m.opponentGrid(opponent)
		if !ok {
			return 0, false
		}
		enemyThreat, _ = grid.At(city.X, city.Y)
	}
	if ownThreat > 0 {
		return min(1, float64(enemyThreat)/float64(ownThreat)*.2), true
	}
	if enemyThreat > 0 {
		return 1, true
	}
	return 0, true
}

// MostAtRiskCity returns the selected city's ratio, not the source's last-loop
// ratio. Strict greater-than preserves input/native creation order on ties.
func (m *ObserverAnalysis) MostAtRiskCity(opponent string) (string, int64, bool) {
	if m == nil || !m.ownValuesComplete {
		return "", 0, false
	}
	bestID := ""
	bestValue, bestRatio := 0.0, 0.0
	for _, city := range m.cities {
		ratio, ok := m.CityRisk(city.ID, opponent)
		if !ok {
			return "", 0, false
		}
		value := float64(*city.Value) * ratio
		if value > bestValue {
			bestID, bestValue, bestRatio = city.ID, value, ratio
		}
	}
	if bestID == "" {
		return "", 0, false
	}
	return bestID, int64(bestRatio * 100), true
}

// ConventionalAtRiskValuePercent intentionally excludes nuclear bookkeeping.
// Strategic-weapon intelligence needs a separate explicit known/unknown input;
// the source's -1 sentinel must never be used as an array index.
func (m *ObserverAnalysis) ConventionalAtRiskValuePercent(opponent string) (int64, bool) {
	if m == nil || !m.ownValuesComplete || m.ownTotalValue <= 0 {
		return 0, false
	}
	total := 0.0
	for _, city := range m.cities {
		ratio, ok := m.CityRisk(city.ID, opponent)
		if !ok {
			return 0, false
		}
		total += float64(*city.Value) * ratio
	}
	return int64(total / float64(m.ownTotalValue) * 100), true
}
