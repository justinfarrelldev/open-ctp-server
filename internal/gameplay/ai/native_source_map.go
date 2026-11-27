package ai

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

// SAME immutable Map model: no foreign arsenal census, second private map or
// fabricated zero for unavailable weapon/value/defense information.
func produceNativeMapDiplomaticRisks(ctx context.Context, model *retail.ObserverAnalysis, relations []retail.AnalysisRelation, actor string) ([]engine.NativeObservedDiplomaticRisk, error) {
	if ctx == nil || model == nil {
		return nil, fmt.Errorf("source map risk requires actual observer model")
	}
	out := []engine.NativeObservedDiplomaticRisk{}
	for _, relation := range relations {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if relation.PlayerID == actor {
			continue
		}
		row := engine.NativeObservedDiplomaticRisk{PlayerID: relation.PlayerID}
		if value, known := model.StrategicAtRiskValue(relation.PlayerID); known {
			percent := value.Percent
			// Even exact arithmetic over admitted public facts cannot certify
			// the absence of unobserved conventional foreign forces (AI-001).
			row.Percent, row.Estimated = &percent, true
		}
		out = append(out, row)
	}
	return out, nil
}

// The actual MapAnalysis callback uses ONLY this owner's prepared ordinary DTO.
// Foreign contributions remain observed estimates, never a live HP/census or
// a certificate that an unobserved enemy is absent. The same function runs in
// read planning and independently after the original locked command/work CAS.
func produceNativeSourceMap(ctx context.Context, in ControllerInput, ref engine.NativeSourceCallbackReference) (engine.NativeParticipantMapAnalysis, error) {
	var zero engine.NativeParticipantMapAnalysis
	if in.SourceCallback == nil || *in.SourceCallback != ref || ref.Callback != engine.NativeSourceCallbackMapAnalysis || ref.Actor != in.Projection.ViewerPlayerID {
		return zero, fmt.Errorf("map producer requires actual owned callback")
	}
	frame, err := ObserveStrategicFrame(ctx, in, nil)
	if err != nil {
		return zero, err
	}
	model, err := retail.NewObserverAnalysis(ctx, frame.Analysis)
	if err != nil {
		return zero, err
	}
	convert := func(v retail.AnalysisValues) engine.NativeObservedAnalysisValues {
		return engine.NativeObservedAnalysisValues{Threat: v.Threat, Power: v.Power, EnemyValue: v.EnemyValue, AlliedValue: v.AlliedValue, ValueIncomplete: v.ValueIncomplete, Estimated: v.Estimated}
	}
	out := engine.NativeParticipantMapAnalysis{Version: engine.NativeObserverStrategyVersion, Callback: ref, Incomplete: true, ActualMaximumKnown: false, ObservedThreatEstimate: frame.ObservedThreatEstimate, Maxima: convert(model.Maxima()), Cells: []engine.NativeObservedAnalysisCell{}, Missing: append([]string{}, frame.Missing...)}
	out.ObservedSettledContinentSize = frame.ObservedSettledContinentSize
	out.OwnCityRanks, err = observedOwnCityRanks(ctx, frame, model)
	if err != nil {
		return zero, err
	}
	out.Missing = append(out.Missing, "observer-estimate-not-actual-foreign-maximum")
	out.PeerRisks, err = produceNativeMapDiplomaticRisks(ctx, model, frame.Analysis.Relations, in.Projection.ViewerPlayerID)
	if err != nil {
		return zero, err
	}
	// Reuse the same admitted force observations that built this map. Never
	// inspect canonical foreign units, cargo, treasury or cached statistics.
	observedCosts := map[string]int64{}
	for _, force := range frame.Analysis.Forces {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if force.Value < 0 || force.Value > math.MaxInt32-observedCosts[force.OwnerID] {
			return zero, fmt.Errorf("observed force-cost lower bound overflow")
		}
		observedCosts[force.OwnerID] += force.Value
	}
	arsenals := make(map[string]*int64, len(frame.Facts.Opponents))
	for _, opponent := range frame.Facts.Opponents {
		if opponent.Contact && !opponent.Barbarian && opponent.NuclearCount != nil {
			count := *opponent.NuclearCount
			arsenals[opponent.PlayerID] = &count
		}
	}
	for _, relation := range frame.Analysis.Relations {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		total, known := model.ActorTotals(relation.PlayerID)
		if !known {
			continue
		}
		lower := observedCosts[relation.PlayerID]
		out.PeerTotals = append(out.PeerTotals, engine.NativeObservedActorTotals{PlayerID: relation.PlayerID, Threat: total.Threat, Value: total.Value, ValueIncomplete: total.ValueIncomplete, Estimated: total.Estimated, UnitCostLowerBound: &lower, ObservedNuclearWeapons: arsenals[relation.PlayerID]})
	}
	out.OwnNuclearWeapons, err = sourceOwnerNuclearCount(ctx, in)
	if err != nil {
		return zero, err
	}
	if frame.WarCountKnown {
		v := frame.Facts.AtWarCount
		out.WarCount = &v
	}
	if frame.Empire.CityCountKnown {
		v := frame.Empire.CityCount
		out.OwnCityCount = &v
	}
	if frame.Empire.PopulationKnown {
		v := frame.Empire.Population
		out.OwnPopulation = &v
	}
	if frame.Facts.AverageSettledContinentSize != nil {
		v := *frame.Facts.AverageSettledContinentSize
		out.AverageSettledContinentSize = &v
	}
	// Keep the actual computed fields on authorized observed/remembered cells.
	// Public geometry alone does not authorize targets on unexplored cells.
	for _, tile := range in.Projection.Tiles {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		x, xok := observerCoordinate(tile.X, in.Projection.World.MinX, in.Projection.World.Width)
		y, yok := observerCoordinate(tile.Y, in.Projection.World.MinY, in.Projection.World.Height)
		if !xok || !yok {
			return zero, fmt.Errorf("invalid observed map position")
		}
		values, known := model.At(x, y)
		if !known {
			return zero, fmt.Errorf("observer analysis omitted admitted cell")
		}
		out.Cells = append(out.Cells, engine.NativeObservedAnalysisCell{TileID: tile.ID, X: x, Y: y, Values: convert(values)})
	}
	return out, ctx.Err()
}

// Suppress the whole table if even one own city lacks a current location or
// native rank inputs. A partial cohort silently changes every relative rank.
func observedOwnCityRanks(ctx context.Context, frame StrategicFrame, model *retail.ObserverAnalysis) ([]engine.NativeObservedCityRank, error) {
	if !frame.Empire.CityCountKnown {
		return nil, nil
	}
	var rows []engine.NativeObservedCityRank
	for _, c := range frame.Analysis.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if c.OwnerID != frame.Analysis.ViewerID {
			continue
		}
		r, ok := model.CityRanks(c.ID)
		if !ok {
			return nil, nil
		}
		rows = append(rows, engine.NativeObservedCityRank{CityID: c.ID, Ranks: r})
	}
	if int64(len(rows)) != frame.Empire.CityCount {
		return nil, nil
	}
	return rows, nil
}

// ChooseLockedMap returns observer data only. Scope binding and all writes
// belong to the engine after this call returns.
func ChooseLockedMap(view visibility.LockedMapView, h engine.LockedNativeDecisionInput) (engine.NativeParticipantMapAnalysis, error) {
	in := ControllerInput{Projection: view.Projection, NativeProgram: &view.Program, SourceCallback: &h.Callback, GameID: h.GameID, EventSequence: h.Sequence, Version: h.ControllerVersion, RulesHash: h.Callback.RulesHash, CatalogHash: h.Callback.ProgramHash, Work: h.OldWork}
	return produceNativeSourceMap(context.Background(), in, h.Callback)
}
