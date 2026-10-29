package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func TestSettlementHistoryRejectsImpossibleZeroEventRevision(t *testing.T) {
	input := settlementControllerFixture()
	input.EventSequence = 0
	input.Projection.Revision = 0
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := BeginSettlementCityHistory(context.Background(), input, plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	input.EventSequence = 1
	input.Projection.Revision = 1
	input.Projection.Cities[0].Population = 6
	event := settlementPopulationEvent(1, 0, 5, 6)
	event.Revision = 0
	page := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 1, ActorOrdinal: -1}, true, event)
	if _, err := ReplaySettlementCityHistory(context.Background(), input, baseline, page); err == nil {
		t.Fatal("event revision0 passed component replay admission")
	}
}
func TestSettlementHistoryCannotSkipKnownPartialParentRemainder(t *testing.T) {
	input, baseline := settlementEventBaseline(t)
	input.EventSequence = 3
	input.Projection.Revision = 3
	input.Projection.Cities[0].Population = 6
	first := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: 0}, false, settlementPopulationEvent(2, 0, 5, 6))
	memory, err := ReplaySettlementCityHistory(context.Background(), input, baseline, first)
	if err != nil {
		t.Fatal(err)
	}
	skipped := settlementPage(input, memory.Cursor, CityHistoryCursor{Sequence: 3, ActorOrdinal: -1}, true)
	if _, err := ReplaySettlementCityHistory(context.Background(), input, memory, skipped); err == nil {
		t.Fatal("known partial parent remainder silently skipped at unchanged final snapshot")
	}
}

func TestSettlementHistoryResumedParentCannotChangeRevision(t *testing.T) {
	input, baseline := settlementEventBaseline(t)
	input.EventSequence = 3
	input.Projection.Revision = 3
	first := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: 0}, false, settlementPopulationEvent(2, 0, 5, 6))
	first.ThroughSequence = 2
	memory, err := ReplaySettlementCityHistory(context.Background(), input, baseline, first)
	if err != nil {
		t.Fatal(err)
	}
	event := settlementPopulationEvent(2, 1, 6, 5)
	event.Revision = 3
	page := settlementPage(input, memory.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, event)
	page.ThroughSequence = 2
	if _, err := ReplaySettlementCityHistory(context.Background(), input, memory, page); err == nil {
		t.Fatal("same canonical parent changed revision across private replay pages")
	}
}

func TestSettlementHistoryPreservesTransientCaptureBoundsAfterLoss(t *testing.T) {
	input, baseline := settlementEventBaseline(t)
	input.EventSequence = 3
	input.Projection.Revision = 3
	gain := CityHistoryEntry{Sequence: 2, Revision: 2, Observation: engine.AICityObservation{Turn: 1, Kind: engine.AICityCaptured, PlayerID: "own", CityID: "transient", TileID: "7,7", PositionKnown: true, X: 7, Y: 7, Population: 6}}
	loss := gain
	loss.Sequence = 3
	loss.Revision = 3
	loss.Observation.Kind = engine.AICityLost
	loss.Observation.PreviousPopulation = 6
	loss.Observation.PositionKnown = false
	loss.Observation.X = 0
	loss.Observation.Y = 0
	page := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 3, ActorOrdinal: -1}, true, gain, loss)
	memory, err := ReplaySettlementCityHistory(context.Background(), input, baseline, page)
	if err != nil {
		t.Fatal(err)
	}
	if len(memory.State.Cities) != 1 || memory.State.Cities[0].ID != "home" || memory.State.Bounds.XStart != 4 || memory.State.Bounds.XLength != 5 || memory.State.Bounds.YStart != 4 || memory.State.Bounds.YLength != 5 {
		t.Fatalf("lost own transient capture contracted source bounds: %+v", memory.State)
	}
}
func TestSettlementHistoryFinishesOlderFrontierBeforeExtendingSnapshot(t *testing.T) {
	input, baseline := settlementEventBaseline(t)
	input.EventSequence = 3
	input.Projection.Revision = 3
	first := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: 0}, false, settlementPopulationEvent(2, 0, 5, 6))
	first.ThroughSequence = 2
	memory, err := ReplaySettlementCityHistory(context.Background(), input, baseline, first)
	if err != nil {
		t.Fatal(err)
	}
	last := settlementPage(input, memory.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, settlementPopulationEvent(2, 1, 6, 5))
	if _, err := ReplaySettlementCityHistory(context.Background(), input, memory, last); err == nil {
		t.Fatal("pending drain switched to a different frontier")
	}
	last.ThroughSequence = 2
	memory, err = ReplaySettlementCityHistory(context.Background(), input, memory, last)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PlanSettlementFromEventMemory(context.Background(), input, memory, retail.SettlementPolicy{}); err == nil {
		t.Fatal("older completed frontier silently covered newer snapshot")
	}
	empty := settlementPage(input, memory.Cursor, CityHistoryCursor{Sequence: 3, ActorOrdinal: -1}, true)
	memory, err = ReplaySettlementCityHistory(context.Background(), input, memory, empty)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PlanSettlementFromEventMemory(context.Background(), input, memory, retail.SettlementPolicy{}); err != nil {
		t.Fatal(err)
	}
}
