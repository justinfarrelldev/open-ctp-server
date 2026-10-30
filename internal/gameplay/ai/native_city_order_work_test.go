package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func savedNativeCityOrder(t *testing.T) (ControllerInput, SettlementEventMemory) {
	t.Helper()
	ctx := context.Background()
	in, memory := emptyOrderedCityBaseline(t)
	work, err := PrepareSettlementHistoryCheckpoint(ctx, in, memory)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	in.EventSequence = 2
	in.Projection.Revision = 2
	in.Projection.Cities = []visibility.CityProjection{{ID: "A", OwnerID: "own", TileID: "6,6", Population: 1}, {ID: "Z", OwnerID: "own", TileID: "4,4", Population: 1}}
	page := settlementPage(in, memory.Cursor, CityHistoryCursor{Sequence: 2, ActorOrdinal: -1}, true, nativeCityFact(2, 0, engine.AICityCreated, "Z", "4,4", 4, 4, 0), nativeCityFact(2, 1, engine.AICityCaptured, "A", "6,6", 6, 6, 0))
	memory, err = ReplaySettlementCityHistory(ctx, in, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	work, err = PrepareSettlementHistoryCheckpoint(ctx, in, memory)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	return in, memory
}
func TestNativeCityOrderRawOpaqueDraftCannotSortAwayActualHistory(t *testing.T) {
	ctx := context.Background()
	in, memory := savedNativeCityOrder(t)
	memory.CityOrder = []string{"A", "Z"}
	batch, err := NewControllerWorkBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	root, err := controllerWorkRoot(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, err := EncodeSettlementEventMemory(memory)
	if err != nil {
		t.Fatal(err)
	}
	work, err := prepareControllerComponentWork(in, root, settlementHistoryWorkKey, raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	if err := batch.Append(ctx, work); err == nil {
		t.Fatal("opaque work checksum replaced native city append order with canonical ID sort")
	}
}
func TestNativeCityOrderAlreadyDrainedEmptyPageDoesNotInventProofChange(t *testing.T) {
	ctx := context.Background()
	in, memory := emptyOrderedCityBaseline(t)
	work, err := PrepareSettlementHistoryCheckpoint(ctx, in, memory)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	page := settlementPage(in, memory.Cursor, memory.Cursor, true)
	same, err := ReplaySettlementCityHistory(ctx, in, memory, page)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareSettlementHistoryCheckpoint(ctx, in, same); err != nil {
		t.Fatal("already drained empty own history introduced artificial order proof progress", err)
	}
}
func TestNativeCityOrderCannotInventDrainWithoutAnOwnedPage(t *testing.T) {
	ctx := context.Background()
	in, memory := emptyOrderedCityBaseline(t)
	work, err := PrepareSettlementHistoryCheckpoint(ctx, in, memory)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	in.EventSequence++
	in.Projection.Revision++
	memory.TargetSequence = in.EventSequence
	memory.Draining = true
	if _, err := PrepareSettlementHistoryCheckpoint(ctx, in, memory); err == nil {
		t.Fatal("native city-order frontier changed without any supplied owner history page")
	}
}
func TestNativeCityOrderNoSavedLegacyRebindingOrMissingPage(t *testing.T) {
	ctx := context.Background()
	in, legacy := settlementEventBaseline(t)
	work, err := PrepareSettlementHistoryCheckpoint(ctx, in, legacy)
	if err != nil {
		t.Fatal(err)
	}
	in.Work = &work.Next
	legacy.CityOrderVersion = NativeCityOrderVersion
	legacy.CityOrder = []string{"home"}
	legacy.CityOrderPage = &CityHistoryPage{Schema: CityHistoryPageVersion, GameID: in.GameID, PlayerID: in.Projection.ViewerPlayerID, RulesHash: in.RulesHash, CatalogHash: in.CatalogHash, Next: legacy.Cursor, ThroughSequence: legacy.TargetSequence, Complete: true}
	if _, err := PrepareSettlementHistoryCheckpoint(ctx, in, legacy); err == nil {
		t.Fatal("legacy order was rebound from sorted snapshot")
	}
	in, memory := savedNativeCityOrder(t)
	memory.CityOrderPage = nil
	if _, err := PrepareSettlementHistoryCheckpoint(ctx, in, memory); err == nil {
		t.Fatal("native city roster dropped exact retained owner-page proof")
	}
}
