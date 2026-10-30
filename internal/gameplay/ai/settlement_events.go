package ai

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

type ObservedSettlementEventPlan struct {
	Memory     SettlementEventMemory
	Selection  retail.SettlementSelection
	Candidates []retail.SettlementCandidate
}

// Only own current cities participate in replay reconciliation. No foreign
// population/radii or canonical tile lookup can supply missing own facts.
func snapshotSettlementCities(ctx context.Context, input ControllerInput) ([]SettlementCityHistory, error) {
	projection := input.Projection
	if len(projection.Tiles) > retail.MaxAnalysisGridCells || len(projection.Cities) > retail.MaxAnalysisGridCells-len(projection.Tiles) {
		return nil, fmt.Errorf("settlement snapshot exceeds bound")
	}
	tiles := make(map[string]visibility.TileProjection, len(projection.Tiles))
	for _, tile := range projection.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, duplicate := tiles[tile.ID]; duplicate {
			return nil, fmt.Errorf("duplicate settlement snapshot tile")
		}
		tiles[tile.ID] = tile
	}
	result := make([]SettlementCityHistory, 0)
	seen := make(map[string]bool)
	for _, city := range projection.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if city.OwnerID != projection.ViewerPlayerID {
			continue
		}
		tile, known := tiles[city.TileID]
		if !known || city.Stale || tile.Stale || strings.TrimSpace(city.ID) == "" || seen[city.ID] || city.Population <= 0 || int64(city.Population) > math.MaxInt32 {
			return nil, fmt.Errorf("incomplete/duplicate own settlement snapshot city")
		}
		seen[city.ID] = true
		x, xok := observerCoordinate(tile.X, projection.World.MinX, projection.World.Width)
		y, yok := observerCoordinate(tile.Y, projection.World.MinY, projection.World.Height)
		if !xok || !yok {
			return nil, fmt.Errorf("own settlement snapshot position is invalid")
		}
		radius := projection.Rules.CityTerritory.SizeForPopulation(city.Population).IntRadius
		result = append(result, SettlementCityHistory{ID: city.ID, TileID: city.TileID, X: x, Y: y, Population: city.Population, InfluenceRadius: radius})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}
func reconcileSettlementSnapshot(ctx context.Context, input ControllerInput, state SettlementMemory) error {
	cities, err := snapshotSettlementCities(ctx, input)
	if err != nil {
		return err
	}
	if !slices.Equal(cities, state.Cities) {
		return fmt.Errorf("%w: owned city roster differs at drained frontier", ErrCityHistoryGap)
	}
	return nil
}

// BeginSettlementCityHistory explicitly establishes a known snapshot/first-army
// baseline. It does not claim to recover any earlier unrecorded chronology or
// opt a legacy game into a different policy.
func BeginSettlementCityHistory(ctx context.Context, input ControllerInput, base SettlementMemory) (SettlementEventMemory, error) {
	memory := SettlementEventMemory{Schema: SettlementEventMemoryVersion, State: base, Cursor: CityHistoryCursor{Sequence: input.EventSequence, ActorOrdinal: -1}, TargetSequence: input.EventSequence}
	if err := validateSettlementEventInput(ctx, input, memory); err != nil {
		return SettlementEventMemory{}, err
	}
	if base.LastRevision != input.Projection.Revision || base.LastTurn != input.Projection.Turn {
		return SettlementEventMemory{}, fmt.Errorf("settlement history baseline is not this snapshot")
	}
	if err := reconcileSettlementSnapshot(ctx, input, base); err != nil {
		return SettlementEventMemory{}, err
	}
	memory.State.Cities = append([]SettlementCityHistory(nil), base.Cities...)
	return memory, nil
}

// PlanSettlementFromEventMemory cannot replace missing intermediate city events
// with the final snapshot. Source scoring/exclusions use the current viewer only
// after the journal cursor reaches that exact snapshot frontier.
func PlanSettlementFromEventMemory(ctx context.Context, input ControllerInput, memory SettlementEventMemory, policy retail.SettlementPolicy) (ObservedSettlementEventPlan, error) {
	if err := validateSettlementEventInput(ctx, input, memory); err != nil {
		return ObservedSettlementEventPlan{}, err
	}
	if memory.Draining || memory.Cursor.Sequence != input.EventSequence || memory.Cursor.ActorOrdinal != -1 {
		return ObservedSettlementEventPlan{}, fmt.Errorf("%w: drain owned city history before planning", ErrCityHistoryGap)
	}
	if err := reconcileSettlementSnapshot(ctx, input, memory.State); err != nil {
		return ObservedSettlementEventPlan{}, err
	}
	plan, err := PlanObservedSettlement(ctx, input, &memory.State, policy)
	if err != nil {
		return ObservedSettlementEventPlan{}, err
	}
	memory.State = plan.Memory
	return ObservedSettlementEventPlan{Memory: memory, Selection: plan.Selection, Candidates: plan.Candidates}, nil
}
