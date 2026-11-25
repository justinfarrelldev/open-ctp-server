package ai

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func admitSettlementHistoryPage(input ControllerInput, memory SettlementEventMemory, page CityHistoryPage) error {
	identity := memory.State.Identity
	if page.Schema != CityHistoryPageVersion || page.GameID != identity.GameID || page.PlayerID != identity.PlayerID || page.RulesHash != identity.RulesHash || page.CatalogHash != identity.AIHash || page.From != memory.Cursor || !validCityHistoryCursor(page.Next) || page.ThroughSequence < page.From.Sequence || page.ThroughSequence > input.EventSequence || page.Next.Sequence > page.ThroughSequence || len(page.Cities) > MaxCityHistoryPageEntries {
		return fmt.Errorf("foreign/invalid settlement history page")
	}
	if memory.Draining && page.ThroughSequence != memory.TargetSequence {
		return fmt.Errorf("settlement history frontier changed mid-drain")
	}
	complete := page.Next.Sequence == page.ThroughSequence && page.Next.ActorOrdinal == -1
	if page.Complete != complete || compareCityHistoryCursor(page.Next, page.From) < 0 || !page.Complete && compareCityHistoryCursor(page.Next, page.From) == 0 {
		return fmt.Errorf("inconsistent/nonprogressing settlement history cursor")
	}
	if page.From.ActorOrdinal >= 0 && (len(page.Cities) == 0 || page.Cities[0].Sequence != page.From.Sequence) {
		return fmt.Errorf("%w: known partial parent remainder missing", ErrCityHistoryGap)
	}
	if len(page.Cities) == 0 && page.Next.ActorOrdinal >= 0 {
		return fmt.Errorf("partial settlement history cursor without facts")
	}
	return nil
}
func settlementEventPosition(state SettlementMemory, fact engine.AICityObservation) (int, int, error) {
	if !fact.PositionKnown {
		return 0, 0, fmt.Errorf("%w: owned city event position unavailable", ErrCityHistoryGap)
	}
	x, xok := observerCoordinate(fact.X, state.OriginX, state.Grid.Width)
	y, yok := observerCoordinate(fact.Y, state.OriginY, state.Grid.Height)
	if !xok || !yok {
		return 0, 0, fmt.Errorf("owned city event position exceeds pinned geometry")
	}
	return x, y, nil
}
func applySettlementCityFact(input ControllerInput, state SettlementMemory, cities map[string]SettlementCityHistory, bounds *retail.EmpireBounds, fact engine.AICityObservation) (*retail.EmpireBounds, error) {
	if fact.PlayerID != state.Identity.PlayerID || strings.TrimSpace(fact.CityID) == "" || !utf8.ValidString(fact.CityID) || strings.TrimSpace(fact.TileID) == "" || !utf8.ValidString(fact.TileID) || fact.Population < 0 || fact.Population == 0 && fact.Kind != engine.AICityCreated || int64(fact.Population) > math.MaxInt32 || fact.PreviousPopulation < 0 || int64(fact.PreviousPopulation) > math.MaxInt32 {
		return nil, fmt.Errorf("invalid/foreign owned settlement city event")
	}
	if !fact.PositionKnown && (fact.X != 0 || fact.Y != 0) {
		return nil, fmt.Errorf("unknown owned city geometry contains coordinates")
	}
	previous, exists := cities[fact.CityID]
	switch fact.Kind {
	case engine.AICityLost:
		if !exists || previous.TileID != fact.TileID || previous.Population != fact.Population || fact.PreviousPopulation != fact.Population {
			return nil, fmt.Errorf("owned city loss is discontinuous")
		}
		if fact.PositionKnown {
			x, y, err := settlementEventPosition(state, fact)
			if err != nil || x != previous.X || y != previous.Y {
				return nil, fmt.Errorf("owned city loss position changed")
			}
		}
		delete(cities, fact.CityID)
		return bounds, nil
	case engine.AICityPopulationChanged:
		if !exists || previous.TileID != fact.TileID || previous.Population != fact.PreviousPopulation || fact.PreviousPopulation == fact.Population || previous.Population == 0 && fact.Population != 1 {
			return nil, fmt.Errorf("owned city growth is discontinuous")
		}
	case engine.AICityCreated, engine.AICityCaptured:
		if exists || fact.PreviousPopulation != 0 {
			return nil, fmt.Errorf("duplicate/inconsistent own city acquisition")
		}
	default:
		return nil, fmt.Errorf("unsupported own settlement city event")
	}
	x, y, err := settlementEventPosition(state, fact)
	if err != nil {
		return nil, err
	}
	if fact.Kind == engine.AICityPopulationChanged && (x != previous.X || y != previous.Y) {
		return nil, fmt.Errorf("owned city moved during population event")
	}
	radius := input.Projection.Rules.CityTerritory.SizeForPopulation(fact.Population).IntRadius
	cities[fact.CityID] = SettlementCityHistory{ID: fact.CityID, TileID: fact.TileID, X: x, Y: y, Population: fact.Population, InfluenceRadius: radius}
	evenRadius := int64(radius)
	if evenRadius%2 != 0 {
		evenRadius++
	}
	update, err := retail.NewEmpireBounds(state.Grid, x, y, evenRadius)
	if err != nil {
		return nil, err
	}
	if bounds == nil {
		return update, nil
	}
	return bounds.Union(update)
}

// ReplaySettlementCityHistory applies only authorized owned facts in exact
// actor/parent order. Every population transition can enlarge historical bounds;
// final shrink/loss cannot erase an intermediate peak. Returned state is owned,
// restartable component data for the existing ordinary-command CAS boundary.
func ReplaySettlementCityHistory(ctx context.Context, input ControllerInput, memory SettlementEventMemory, page CityHistoryPage) (SettlementEventMemory, error) {
	if err := validateSettlementEventInput(ctx, input, memory); err != nil {
		return SettlementEventMemory{}, err
	}
	if err := admitSettlementHistoryPage(input, memory, page); err != nil {
		return SettlementEventMemory{}, err
	}
	result := memory
	result.CityOrder = append([]string(nil), memory.CityOrder...)
	result.State.Cities = append([]SettlementCityHistory(nil), memory.State.Cities...)
	cities := make(map[string]SettlementCityHistory, len(result.State.Cities))
	constructing := 0
	for _, city := range result.State.Cities {
		if err := ctx.Err(); err != nil {
			return SettlementEventMemory{}, err
		}
		cities[city.ID] = city
		if city.Population == 0 {
			constructing++
		}
	}
	bounds, err := retail.RestoreEmpireBounds(result.State.Bounds)
	if err != nil {
		return SettlementEventMemory{}, err
	}
	previousCursor := page.From
	previousRevision := result.State.LastRevision
	previousTurn := result.State.LastTurn
	for _, entry := range page.Cities {
		if err := ctx.Err(); err != nil {
			return SettlementEventMemory{}, err
		}
		fact := entry.Observation
		current := CityHistoryCursor{Sequence: entry.Sequence, ActorOrdinal: fact.Ordinal}
		if !validCityHistoryCursor(current) || fact.Ordinal < 0 || entry.Sequence < 1 || compareCityHistoryCursor(current, previousCursor) <= 0 || entry.Sequence > page.Next.Sequence || entry.Revision < 1 || entry.Revision < previousRevision || entry.Revision > input.Projection.Revision || fact.Turn < previousTurn || fact.Turn > input.Projection.Turn {
			return SettlementEventMemory{}, fmt.Errorf("unordered/stale settlement event fact")
		}
		if entry.Sequence == previousCursor.Sequence {
			if previousCursor.ActorOrdinal < 0 || fact.Ordinal != previousCursor.ActorOrdinal+1 || entry.Revision != previousRevision {
				return SettlementEventMemory{}, fmt.Errorf("settlement actor ordinal/revision discontinuity")
			}
		} else if constructing != 0 {
			return SettlementEventMemory{}, fmt.Errorf("uninitialized settlement city crossed event parents")
		} else if fact.Ordinal != 0 {
			return SettlementEventMemory{}, fmt.Errorf("new settlement parent must start at own ordinal0")
		}
		bounds, err = applySettlementCityFact(input, result.State, cities, bounds, fact)
		if err != nil {
			return SettlementEventMemory{}, err
		}
		if fact.Population == 0 {
			constructing++
		} else if fact.Kind == engine.AICityPopulationChanged && fact.PreviousPopulation == 0 {
			constructing--
		}
		if result.CityOrderVersion != "" {
			result.CityOrder, err = advanceNativeCityOrder(ctx, result.CityOrder, fact)
			if err != nil {
				return SettlementEventMemory{}, err
			}
		}
		previousCursor = current
		previousRevision = entry.Revision
		previousTurn = fact.Turn
	}
	if constructing != 0 && (page.Next.ActorOrdinal < 0 || page.Next.Sequence != previousCursor.Sequence) {
		return SettlementEventMemory{}, fmt.Errorf("settlement parent ended before first population event")
	}
	if len(page.Cities) > 0 {
		if compareCityHistoryCursor(page.Next, previousCursor) < 0 || page.Next.ActorOrdinal >= 0 && page.Next != previousCursor {
			return SettlementEventMemory{}, fmt.Errorf("settlement continuation does not match last owned fact")
		}
		result.State.LastRevision = previousRevision
		result.State.LastTurn = previousTurn
	}
	result.State.Cities = make([]SettlementCityHistory, 0, len(cities))
	for _, city := range cities {
		if err := ctx.Err(); err != nil {
			return SettlementEventMemory{}, err
		}
		result.State.Cities = append(result.State.Cities, city)
	}
	sort.Slice(result.State.Cities, func(i, j int) bool { return result.State.Cities[i].ID < result.State.Cities[j].ID })
	result.State.Bounds = bounds.Checkpoint()
	result.Cursor = page.Next
	result.TargetSequence = page.ThroughSequence
	result.Draining = !page.Complete
	if result.CityOrderVersion != "" && (page.Next != page.From || len(page.Cities) > 0) {
		result.CityOrderPage, err = retainNativeCityOrderPage(page)
		if err != nil {
			return SettlementEventMemory{}, err
		}
	}
	if page.Complete && page.ThroughSequence == input.EventSequence {
		if err := reconcileSettlementSnapshot(ctx, input, result.State); err != nil {
			return SettlementEventMemory{}, err
		}
		result.State.LastRevision = input.Projection.Revision
		result.State.LastTurn = input.Projection.Turn
	}
	if err := captureSettlementFoundingProofs(ctx, input, &result, page); err != nil {
		return SettlementEventMemory{}, err
	}
	if err := validateSettlementEventMemory(ctx, result, memory.State.Identity); err != nil {
		return SettlementEventMemory{}, err
	}
	return result, nil
}
