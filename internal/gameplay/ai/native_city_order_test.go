package ai

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func emptyOrderedCityBaseline(t *testing.T) (ControllerInput, SettlementEventMemory) {
	t.Helper()
	in := settlementControllerFixture()
	in.EventSequence = 1
	in.Projection.Cities = nil
	plan, err := PlanObservedSettlement(context.Background(), in, nil, retail.SettlementPolicy{})
	if err != nil {
		t.Fatal(err)
	}
	memory, err := BeginOrderedSettlementCityHistory(context.Background(), in, plan.Memory)
	if err != nil {
		t.Fatal(err)
	}
	return in, memory
}
func nativeCityFact(sequence int64, ordinal int, kind, id, tile string, x, y, previous int) CityHistoryEntry {
	return CityHistoryEntry{Sequence: sequence, Revision: sequence, Observation: engine.AICityObservation{Ordinal: ordinal, PlayerID: "own", Kind: kind, CityID: id, TileID: tile, X: x, Y: y, PositionKnown: true, Population: 1, PreviousPopulation: previous, Turn: 1}}
}
func TestNativeCityOrderUsesSourceAppendStableDeleteRecaptureNotSortedSnapshot(t *testing.T) {
	// Player::AddCityReference -> Insert appends. RemoveCityReferenceFromPlayer ->
	// DelIndex shifts survivors. Capture appends to the NEW owner's city list.
	ctx := context.Background()
	in, memory := emptyOrderedCityBaseline(t)
	in.EventSequence = 2
	in.Projection.Revision = 2
	in.Projection.Cities = []visibility.CityProjection{{ID: "A", OwnerID: "own", TileID: "6,6", Population: 1}, {ID: "Z", OwnerID: "own", TileID: "4,4", Population: 1}}
	first := settlementPage(in, memory.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: 0}, false, nativeCityFact(2, 0, engine.AICityCreated, "Z", "4,4", 4, 4, 0))
	partial, err := ReplaySettlementCityHistory(ctx, in, memory, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, known, err := ObservedNativeCityOrder(ctx, in, partial); err != nil || known {
		t.Fatal("partial roster became complete native city order", err)
	}
	raw, hash, err := EncodeSettlementEventMemory(partial)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeSettlementEventMemory(ctx, raw, hash, in.Identity())
	if err != nil {
		t.Fatal(err)
	}
	second := settlementPage(in, partial.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, nativeCityFact(2, 1, engine.AICityCaptured, "A", "6,6", 6, 6, 0))
	memory, err = ReplaySettlementCityHistory(ctx, in, restored, second)
	if err != nil {
		t.Fatal(err)
	}
	order, known, err := ObservedNativeCityOrder(ctx, in, memory)
	if err != nil || !known || !reflect.DeepEqual(order, []string{"Z", "A"}) {
		t.Fatal("native append order was sorted/inferred from snapshot", order, err)
	}
	order[0] = "mutated"
	if memory.CityOrder[0] != "Z" {
		t.Fatal("city-order getter leaked mutable private roster")
	}
	in.EventSequence = 3
	in.Projection.Revision = 3
	page := settlementPage(in, memory.Cursor, CityHistoryCursor{Sequence: 3, ActorOrdinal: -1}, true, nativeCityFact(3, 0, engine.AICityLost, "Z", "4,4", 4, 4, 1), nativeCityFact(3, 1, engine.AICityCaptured, "Z", "4,4", 4, 4, 0))
	memory, err = ReplaySettlementCityHistory(ctx, in, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	order, known, err = ObservedNativeCityOrder(ctx, in, memory)
	if err != nil || !known || !reflect.DeepEqual(order, []string{"A", "Z"}) {
		t.Fatal("native loss contracted/misordered survivor or recapture did not append", order, err)
	}
}
func TestNativeCityOrderLegacyUnknownAndNoNonemptyBaselineGuess(t *testing.T) {
	ctx := context.Background()
	in, legacy := settlementEventBaseline(t)
	if _, known, err := ObservedNativeCityOrder(ctx, in, legacy); err != nil || known {
		t.Fatal("sorted old snapshot invented source city-list order", err)
	}
	if _, err := BeginOrderedSettlementCityHistory(ctx, in, legacy.State); err == nil {
		t.Fatal("existing cities got guessed baseline native order")
	}
	raw, _, err := EncodeSettlementEventMemory(legacy)
	if err != nil || strings.Contains(string(raw), "city_order") {
		t.Fatal("legacy bytes acquired order metadata", err)
	}
	emptyIn, ordered := emptyOrderedCityBaseline(t)
	if ordered.CityOrderVersion != NativeCityOrderVersion {
		t.Fatal("empty native list did not explicitly establish known order")
	}
	ordered.CityOrderVersion = "future"
	if _, _, err := ObservedNativeCityOrder(ctx, emptyIn, ordered); err == nil {
		t.Fatal("unknown native city-list semantics accepted")
	}
}
