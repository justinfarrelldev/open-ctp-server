package retail

import (
	"context"
	"fmt"
	"math"
)

// NuclearCount is admitted observation/intelligence, never an implicit actual
// foreign census. A visible-type lower bound can be provided with Complete=false;
// nil means unavailable classification/intelligence, not zero weapons.
type AnalysisWeapons struct {
	PlayerID     string
	NuclearCount *int64
	Complete     bool
}
type AnalysisStrategicRisk struct {
	Percent  int64
	Complete bool
}

func (m *ObserverAnalysis) admitWeapons(ctx context.Context, stocks []AnalysisWeapons) error {
	if len(stocks) > len(m.actors) {
		return fmt.Errorf("observed weapon records exceed actor roster")
	}
	m.weapons = make(map[string]AnalysisWeapons, len(stocks))
	for _, stock := range stocks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, exists := m.byActor[stock.PlayerID]; !exists {
			return fmt.Errorf("weapon intelligence names unknown actor")
		}
		if _, duplicate := m.weapons[stock.PlayerID]; duplicate {
			return fmt.Errorf("duplicate weapon intelligence")
		}
		if stock.NuclearCount == nil {
			if stock.Complete {
				return fmt.Errorf("unavailable arsenal claimed complete")
			}
		} else {
			if *stock.NuclearCount < 0 || *stock.NuclearCount > math.MaxInt32 {
				return fmt.Errorf("invalid observed nuclear count")
			}
			count := *stock.NuclearCount
			stock.NuclearCount = &count
		}
		m.weapons[stock.PlayerID] = stock
	}
	return nil
}
func (m *ObserverAnalysis) observedNuclearThreat(opponent string) (int64, bool, bool) {
	if m == nil {
		return 0, false, false
	}
	if opponent != "" {
		if _, known := m.opponentGrid(opponent); !known {
			return 0, false, false
		}
		stock, known := m.weapons[opponent]
		if !known || stock.NuclearCount == nil {
			return 0, false, false
		}
		return *stock.NuclearCount, stock.Complete, true
	}
	total := int64(0)
	complete := true
	for _, actor := range m.actors {
		relation := actor.relation
		if relation.PlayerID == m.viewerID || !relation.Contact || relation.Neutral {
			continue
		}
		stock, known := m.weapons[relation.PlayerID]
		if !known || stock.NuclearCount == nil {
			return 0, false, false
		}
		total += *stock.NuclearCount
		complete = complete && stock.Complete
	}
	return total, complete, true
}

// StrategicAtRiskValue retains the conventional denominator and explicit city
// order, adding source nuclear risk only from admitted intelligence. AI-016
// replaces the unsafe -1 lookup with aggregation; AI-022 does not waste target
// slots on protected cities. Unknown own defense cannot certify an estimate.
func (m *ObserverAnalysis) StrategicAtRiskValue(opponent string) (AnalysisStrategicRisk, bool) {
	if m == nil || !m.ownValuesComplete || m.ownTotalValue <= 0 {
		return AnalysisStrategicRisk{}, false
	}
	remaining, complete, known := m.observedNuclearThreat(opponent)
	if !known {
		return AnalysisStrategicRisk{}, false
	}
	complete = complete && !m.maxima.Estimated && !m.maxima.ValueIncomplete
	total := 0.0
	for _, city := range m.cities {
		ratio, known := m.CityRisk(city.ID, opponent)
		if !known {
			return AnalysisStrategicRisk{}, false
		}
		if remaining > 0 {
			if city.NuclearSafe == nil {
				return AnalysisStrategicRisk{}, false
			}
			if !*city.NuclearSafe {
				ratio = 1
				remaining--
			}
		}
		total += float64(*city.Value) * ratio
	}
	return AnalysisStrategicRisk{Percent: int64(total / float64(m.ownTotalValue) * 100), Complete: complete}, true
}
