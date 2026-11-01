package engine

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ConvertToShallowWater calls World::SetMovementType, NOT CalcMovementType.
// It replaces the entire raw movement mask including Trade while retaining
// source route objects; later AddTradeRoute restores the cached Trade bit.
func TestNativeCellShallowConversionRetainsObjectsNotDerivedTradeCache(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	ctx := context.Background()
	s.TradeRoutes = []TradeRoute{{ID: "route"}}
	if err := InsertNativeCellTradeRoute(ctx, &s, rt, "t0", "route"); err != nil {
		t.Fatal(err)
	}
	if err := setSourceCellEnvironment(&s, 0, rules.NativeMoveSea|rules.NativeMoveShallowWater, true); err != nil {
		t.Fatal(err)
	}
	if err := validateNativeCellObjects(s); err != nil {
		t.Fatal("actual replacement Movement falsely rejected", err)
	}
	if s.Tiles[0].NativeEnvironment.Movement&rules.NativeMoveTrade != 0 || len(s.Tiles[0].NativeCellObjects.Objects) != 1 {
		t.Fatal("conversion reconstructed Trade or lost route")
	}
	if err := InsertNativeCellTradeRoute(ctx, &s, rt, "t0", "route"); err != nil {
		t.Fatal(err)
	}
	if s.Tiles[0].NativeEnvironment.Movement&rules.NativeMoveTrade == 0 || len(s.Tiles[0].NativeCellObjects.Objects) != 1 {
		t.Fatal("actual IsPresent Add failed to restore Trade")
	}
}
