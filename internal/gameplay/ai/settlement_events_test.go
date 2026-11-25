package ai

import (
	"context"
	"reflect"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

func settlementEventBaseline(t *testing.T) (ControllerInput, SettlementEventMemory) {
	t.Helper()
	input := settlementControllerFixture()
	input.EventSequence = 1
	plan, err := PlanObservedSettlement(context.Background(), input, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	memory, err := BeginSettlementCityHistory(context.Background(), input, plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	return input, memory
}
func settlementPage(input ControllerInput, from, next CityHistoryCursor, complete bool, cities ...CityHistoryEntry) CityHistoryPage {
	return CityHistoryPage{Schema: CityHistoryPageVersion, GameID: input.GameID, PlayerID: input.Projection.ViewerPlayerID, RulesHash: input.RulesHash, CatalogHash: input.CatalogHash, ThroughSequence: input.EventSequence, From: from, Next: next, Complete: complete, Cities: cities}
}
func settlementPopulationEvent(sequence int64, ordinal, old, next int) CityHistoryEntry {
	return CityHistoryEntry{Sequence: sequence, Revision: sequence, Observation: engine.AICityObservation{Ordinal: ordinal, Turn: 1, Kind: engine.AICityPopulationChanged, PlayerID: "own", CityID: "home", TileID: "4,4", PositionKnown: true, X: 4, Y: 4, PreviousPopulation: old, Population: next}}
}
func TestSettlementCityReplayRetainsIntermediateGrowthLostBySnapshot(t *testing.T) {
	// Source HandleCityGrowth -> UpdateBoundingRectangle: odd radius1 rounds to2.
	// Baseline home population5/radius0, accepted growth5->6->5, final snapshot5.
	// Replay must keep bbox[2,6)x[2,6), not unchanged radius0 at(4,4).
	input, baseline := settlementEventBaseline(t)
	input.EventSequence = 2
	input.Projection.Revision = 2
	page := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, settlementPopulationEvent(2, 0, 5, 6), settlementPopulationEvent(2, 1, 6, 5))
	memory, err := ReplaySettlementCityHistory(context.Background(), input, baseline, page)
	if err != nil {
		t.Fatal(err)
	}
	if memory.State.Bounds.XStart != 2 || memory.State.Bounds.XLength != 4 || memory.State.Bounds.YStart != 2 || memory.State.Bounds.YLength != 4 || memory.Cursor != page.Next || memory.Draining {
		t.Fatalf("intermediate growth bbox=%+v", memory)
	}
	if baseline.State.Bounds.XLength != 0 || baseline.State.Cities[0].Population != 5 {
		t.Fatal("replay mutated previous owned memory")
	}
	plan, err := PlanSettlementFromEventMemory(context.Background(), input, memory, retail.SettlementPolicy{MinimumDistance: 4})
	if err != nil || plan.Memory.State.Bounds != memory.State.Bounds {
		t.Fatal("history-drained planning replaced peak with snapshot-only bounds")
	}
}
func TestSettlementHistoryPartialParentRestartAndPlanningGate(t *testing.T) {
	input, baseline := settlementEventBaseline(t)
	input.EventSequence = 2
	input.Projection.Revision = 2
	first := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: 0}, false, settlementPopulationEvent(2, 0, 5, 6))
	intermediate, err := ReplaySettlementCityHistory(context.Background(), input, baseline, first)
	if err != nil || !intermediate.Draining {
		t.Fatal("partial parent was not tracked")
	}
	if _, err := PlanSettlementFromEventMemory(context.Background(), input, intermediate, retail.SettlementPolicy{}); err == nil {
		t.Fatal("planning bypassed undrained authoritative history")
	}
	raw, hash, err := EncodeSettlementEventMemory(intermediate)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeSettlementEventMemory(context.Background(), raw, hash, baseline.State.Identity)
	if err != nil {
		t.Fatal(err)
	}
	final := settlementPage(input, intermediate.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, settlementPopulationEvent(2, 1, 6, 5))
	one, err := ReplaySettlementCityHistory(context.Background(), input, intermediate, final)
	if err != nil {
		t.Fatal(err)
	}
	two, err := ReplaySettlementCityHistory(context.Background(), input, restored, final)
	if err != nil || !reflect.DeepEqual(one, two) {
		t.Fatal("page-boundary restart changed own history")
	}
	if _, err := ReplaySettlementCityHistory(context.Background(), input, two, final); err == nil {
		t.Fatal("duplicate page re-applied")
	}
}
func TestSettlementCityReplayRejectsForeignDiscontinuityAndSnapshotMismatch(t *testing.T) {
	for _, kind := range []string{"foreign", "previous", "position", "ordinal", "pin", "false-complete", "snapshot"} {
		t.Run(kind, func(t *testing.T) {
			input, baseline := settlementEventBaseline(t)
			input.EventSequence = 2
			input.Projection.Revision = 2
			if kind != "snapshot" {
				input.Projection.Cities[0].Population = 6
			}
			event := settlementPopulationEvent(2, 0, 5, 6)
			page := settlementPage(input, baseline.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, event)
			switch kind {
			case "foreign":
				page.Cities[0].Observation.PlayerID = "foreign"
			case "previous":
				page.Cities[0].Observation.PreviousPopulation = 4
			case "position":
				page.Cities[0].Observation.PositionKnown = false
			case "ordinal":
				page.Cities[0].Observation.Ordinal = 2
			case "pin":
				page.CatalogHash = input.RulesHash
			case "false-complete":
				page.Next.ActorOrdinal = 0
			}
			if _, err := ReplaySettlementCityHistory(context.Background(), input, baseline, page); err == nil {
				t.Fatal("foreign/missing/discontinuous or snapshot-inconsistent own history accepted")
			}
		})
	}
}

func TestSettlementReplayNativeConstructorBeforeMakePop(t *testing.T) {
	ctx := context.Background()
	in, memory := emptyOrderedCityBaseline(t)
	in.EventSequence, in.Projection.Revision = 2, 2
	in.Projection.Cities = settlementControllerFixture().Projection.Cities
	in.Projection.Cities[0].Population = 1
	birth := nativeCityFact(2, 0, engine.AICityCreated, "home", "4,4", 4, 4, 0)
	birth.Observation.Population = 0
	partial, err := ReplaySettlementCityHistory(ctx, in, memory, settlementPage(in, memory.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: 0}, false, birth))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := EncodeSettlementMemory(partial.State); err == nil {
		t.Fatal("constructor became a standalone planning snapshot")
	}
	if _, err := ReplaySettlementCityHistory(ctx, in, memory, settlementPage(in, memory.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, birth)); err == nil {
		t.Fatal("incomplete founding parent accepted as complete")
	}
	if _, err := ReplaySettlementCityHistory(ctx, in, partial, settlementPage(in, partial.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, settlementPopulationEvent(2, 1, 0, 2))); err == nil {
		t.Fatal("missing first MakePop hidden by a later population")
	}
	raw, hash, err := EncodeSettlementEventMemory(partial)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeSettlementEventMemory(ctx, raw, hash, in.Identity())
	if err != nil {
		t.Fatal(err)
	}
	done, err := ReplaySettlementCityHistory(ctx, in, restored, settlementPage(in, restored.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, settlementPopulationEvent(2, 1, 0, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if done.Draining || len(done.CityOrder) != 1 || done.State.Cities[0].Population != 1 {
		t.Fatalf("missing initialized city: %+v", done)
	}
}
