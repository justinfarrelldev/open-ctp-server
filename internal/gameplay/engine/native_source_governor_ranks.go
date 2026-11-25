package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type nativeGovernorRankSample struct {
	id                                                     string
	production, growth, commerce, happiness, threat, power float64
}

func (s nativeGovernorRankSample) extrema() [5]float64 {
	return [5]float64{s.production, s.growth, s.commerce, s.happiness, s.threat}
}

func nativeOwnedGovernorRanks(samples []nativeGovernorRankSample, maxPower float64) map[string]retail.CityRanks {
	ranks := make(map[string]retail.CityRanks, len(samples))
	if len(samples) == 0 {
		return ranks
	}
	low, high := samples[0].extrema(), samples[0].extrema()
	for _, sample := range samples[1:] {
		for i, v := range sample.extrema() {
			low[i], high[i] = min(low[i], v), max(high[i], v)
		}
	}
	for _, sample := range samples {
		values := [5]float64{3: 1} // GetHappinessRank returns 1 for tied values.
		for i, v := range sample.extrema() {
			if high[i] > low[i] {
				values[i] = (v - low[i]) / (high[i] - low[i])
			}
		}
		power := 0.0
		if maxPower > 0 {
			power = min(1, sample.power/maxPower)
		}
		ranks[sample.id] = retail.CityRanks{Production: values[0], Growth: values[1], Commerce: values[2], Happiness: values[3], Threat: values[4], Power: power}
	}
	return ranks
}

// Use the current owned CityBegin results and the retained observer grid. A
// city change between Map and Governor never causes a foreign census.
func prepareNativeGovernorRanks(ctx context.Context, state State, actor string, r *rules.RuntimeRules, ids []string) (map[string]retail.CityRanks, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil {
		return nil, err
	}
	if cursor == nil || cursor.SourceRound == nil || cursor.MapAnalysis == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	analysis := cursor.MapAnalysis
	ref := analysis.Callback
	if ref.PlayerRound != *cursor.SourceRound || ref.ParticipantInvocation != cursor.Invocation || ref.Actor != actor {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	// Prefer the owner's ranked Map snapshot for this invocation. If the
	// roster changed during CityBegin, rank the new roster as one cohort;
	// never mix two different denominators or consult foreign cities.
	if len(ids) == 1 {
		if rank, ok := nativeSourceProductionRanks(cursor, ids[0]); ok && (analysis.OwnCityRanks == nil || len(analysis.OwnCityRanks) == 1) {
			return map[string]retail.CityRanks{ids[0]: rank}, nil
		}
	} else if len(ids) == len(analysis.OwnCityRanks) {
		retained := make(map[string]retail.CityRanks, len(ids))
		for _, row := range analysis.OwnCityRanks {
			retained[row.CityID] = row.Ranks
		}
		match := true
		for _, id := range ids {
			if _, ok := retained[id]; !ok {
				match = false
				break
			}
		}
		if match {
			return retained, nil
		}
	}
	cells := make(map[string]NativeObservedAnalysisValues, len(analysis.Cells))
	for _, cell := range analysis.Cells {
		cells[cell.TileID] = cell.Values
	}
	samples := make([]nativeGovernorRankSample, 0, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		city, known := cityByID(state, id)
		if !known || city.OwnerID != actor || city.NativeEconomy == nil {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		econ := city.NativeEconomy
		cell, known := cells[city.TileID]
		if econ.OwnerID != actor || econ.RulesHash != state.Rules.ContentHash || !econ.Evaluated || !econ.ProductionKnown || econ.TurnState == nil || math.IsNaN(econ.Happiness) || math.IsInf(econ.Happiness, 0) || !known || cell.Threat < 0 || cell.Power < 0 {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		begin := econ.TurnState.LastBegin
		if begin == nil || econ.TurnState.CityID != id || begin.Actor != actor || begin.PlayerRound != ref.PlayerRound || begin.ParticipantInvocation != ref.ParticipantInvocation || begin.FrameGeneration <= ref.FrameGeneration {
			return nil, ErrNativeSourceTurnCallbacksUnavailable
		}
		samples = append(samples, nativeGovernorRankSample{id: id, production: float64(econ.GrossProduction), growth: float64(econ.GrowthRate), commerce: float64(econ.GrossGold), happiness: econ.Happiness, threat: float64(cell.Threat), power: float64(cell.Power)})
	}
	return nativeOwnedGovernorRanks(samples, float64(analysis.Maxima.Power)), nil
}

// Use the owner's Map snapshot for this Begin, never a global city census.
// Old singleton snapshots attest tied ranges without storing absolute metrics.
func nativeSourceProductionRanks(cursor *NativeParticipantCursor, cityID string) (retail.CityRanks, bool) {
	if cursor == nil || cursor.SourceRound == nil || cursor.MapAnalysis == nil || cityID == "" {
		return retail.CityRanks{}, false
	}
	m := cursor.MapAnalysis
	if m.Callback.Actor != cursor.PlayerID || m.Callback.PlayerRound != *cursor.SourceRound || m.Callback.ParticipantInvocation != cursor.Invocation {
		return retail.CityRanks{}, false
	}
	if m.OwnCityRanks == nil {
		return retail.CityRanks{}, m.SingletonRankCityID == cityID
	}
	return m.ObservedOwnCityRanks(cityID)
}
