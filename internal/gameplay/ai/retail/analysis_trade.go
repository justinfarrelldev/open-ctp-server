package retail

import (
	"context"
	"fmt"
	"math"
	"strings"
)

type AnalysisPirate struct {
	PlayerID string
	X, Y     int
}
type AnalysisTradeRoute struct {
	ID, OwnerID string
	Value       *int64
	// Nil is unknown. An observed empty path is unusable (AI-004), never a
	// request to fill geography from the canonical world or divide by zero.
	Path        *[][2]int
	PiracyKnown bool
	Pirate      *AnalysisPirate
}
type AnalysisTradeStats struct {
	AtRiskTotal, AtRiskMaximum, PiracyLossTotal, PiracyLossMaximum int64
	RiskKnown, PiracyKnown                                         bool
}

func (m *ObserverAnalysis) admitTradeRoutes(ctx context.Context, routes []AnalysisTradeRoute, valueSeeds [][]AnalysisGridSeed, remaining int) error {
	riskSeeds := make([][]AnalysisGridSeed, len(m.actors))
	lossSeeds := make([][]AnalysisGridSeed, len(m.actors))
	m.piracyIncome = make(map[[2]string]int64)
	for i := range m.actors {
		m.actors[i].tradeRiskKnown = true
		m.actors[i].piracyKnown = true
	}
	ids := make(map[string]bool, len(routes))
	remaining -= len(routes)
	validPosition := func(x, y int) bool { return x >= 0 && y >= 0 && x < m.config.Width && y < m.config.Height }
	for _, route := range routes {
		if err := ctx.Err(); err != nil {
			return err
		}
		victim, exists := m.byActor[route.OwnerID]
		if !exists || strings.TrimSpace(route.ID) == "" || ids[route.ID] || route.Value != nil && (*route.Value < 0 || *route.Value > math.MaxInt32) || route.Pirate != nil && !route.PiracyKnown {
			return fmt.Errorf("invalid observed trade route")
		}
		ids[route.ID] = true
		pirate := -1
		if route.Pirate != nil {
			var ok bool
			pirate, ok = m.byActor[route.Pirate.PlayerID]
			if !ok || !validPosition(route.Pirate.X, route.Pirate.Y) {
				return fmt.Errorf("invalid observed pirate")
			}
		}
		if route.Path != nil {
			if len(*route.Path) > remaining {
				return fmt.Errorf("observed trade paths exceed work/seed bound")
			}
			remaining -= len(*route.Path)
			for _, point := range *route.Path {
				if err := ctx.Err(); err != nil {
					return err
				}
				if !validPosition(point[0], point[1]) {
					return fmt.Errorf("invalid observed trade path coordinate")
				}
			}
		}
		if route.Value == nil || route.Path == nil || len(*route.Path) == 0 {
			m.actors[victim].tradeRiskKnown = false
		} else {
			// Keep source floating operation order and truncation, rather than exact
			// integer division or assigning residuals that change per-cell priorities.
			perCell := math.Trunc(float64(*route.Value) / float64(len(*route.Path)) * 1000)
			if perCell > math.MaxInt32 {
				return fmt.Errorf("trade per-cell value exceeds source integer range")
			}
			for _, point := range *route.Path {
				if err := ctx.Err(); err != nil {
					return err
				}
				riskSeeds[victim] = append(riskSeeds[victim], AnalysisGridSeed{X: point[0], Y: point[1], Value: int64(perCell)})
			}
		}
		if !route.PiracyKnown || (route.Pirate != nil && route.Value == nil) {
			m.actors[victim].piracyKnown = false
			if pirate >= 0 {
				m.actors[pirate].valueIncomplete = true
				if route.Pirate.PlayerID == m.viewerID {
					m.ownValuesComplete = false
				}
			} else if !route.PiracyKnown {
				m.piracyValuesIncomplete = true
			}
			continue
		}
		if pirate < 0 {
			continue
		}
		credit := AnalysisGridSeed{X: route.Pirate.X, Y: route.Pirate.Y, Value: *route.Value}
		lossSeeds[victim] = append(lossSeeds[victim], credit)
		// AI-019: all credits precede every field build; a later pirate's Clear
		// cannot erase earlier victim contributions based on actor roster ordinal.
		valueSeeds[pirate] = append(valueSeeds[pirate], credit)
		key := [2]string{route.Pirate.PlayerID, route.OwnerID}
		sum, err := checkedGovernorAdd(m.piracyIncome[key], *route.Value)
		if err != nil {
			return err
		}
		m.piracyIncome[key] = sum
	}
	for index := range m.actors {
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		m.actors[index].tradeRisk, err = NewAnalysisGrid(m.config, riskSeeds[index])
		if err != nil {
			return err
		}
		m.actors[index].piracyLoss, err = NewAnalysisGrid(m.config, lossSeeds[index])
		if err != nil {
			return err
		}
		// Source BeginTurn relaxes threat/value only, never trade or piracy loss.
	}
	return nil
}
func (m *ObserverAnalysis) tradeActor(playerID string) (*analysisActor, bool) {
	if m == nil {
		return nil, false
	}
	index, ok := m.byActor[playerID]
	if !ok || playerID != m.viewerID && !m.actors[index].relation.Contact {
		return nil, false
	}
	row := &m.actors[index]
	if row.tradeRisk == nil || row.piracyLoss == nil {
		return nil, false
	}
	return row, true
}

// TradeStats describes admitted observed routes, not an omniscient foreign
// census. Numerical partial contributions are qualified by the knowledge flags.
func (m *ObserverAnalysis) TradeStats(playerID string) (AnalysisTradeStats, bool) {
	row, ok := m.tradeActor(playerID)
	if !ok {
		return AnalysisTradeStats{}, false
	}
	risk, loss := row.tradeRisk.Stats(), row.piracyLoss.Stats()
	return AnalysisTradeStats{AtRiskTotal: risk.Total / 1000, AtRiskMaximum: risk.Maximum / 1000, PiracyLossTotal: loss.Total, PiracyLossMaximum: loss.Maximum, RiskKnown: row.tradeRiskKnown, PiracyKnown: row.piracyKnown}, true
}
func (m *ObserverAnalysis) TradeAtRisk(playerID string, x, y int) (int64, bool) {
	row, ok := m.tradeActor(playerID)
	if !ok || !row.tradeRiskKnown {
		return 0, false
	}
	value, ok := row.tradeRisk.At(x, y)
	return value / 1000, ok
}
func (m *ObserverAnalysis) PiracyLoss(playerID string, x, y int) (int64, bool) {
	row, ok := m.tradeActor(playerID)
	if !ok || !row.piracyKnown {
		return 0, false
	}
	return row.piracyLoss.At(x, y)
}
func (m *ObserverAnalysis) PiracyIncome(pirateID, victimID string) (int64, bool) {
	victim, ok := m.tradeActor(victimID)
	if !ok || !victim.piracyKnown {
		return 0, false
	}
	if _, ok := m.tradeActor(pirateID); !ok {
		return 0, false
	}
	return m.piracyIncome[[2]string{pirateID, victimID}], true
}
