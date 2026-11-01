package engine

import (
	"bytes"
	"context"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"testing"
)

// Cell.cpp312–419 does not read ResourceRecord Food/Production/Gold; those
// fields must not become an invented cell bonus merely because they are pinned.
func TestNativeGoodsMetadataDoesNotInventOrdinaryCellYield(t *testing.T) {
	state, _ := nativeGoodsWorldState(t)
	rt, err := runtimeRulesForState(state)
	if err != nil {
		t.Fatal(err)
	}
	inspector, err := newNativeEconomicInspectorContext(context.Background(), state, rt, nil)
	if err != nil {
		t.Fatal(err)
	}
	tile := state.Tiles[0]
	withGood, err := inspector.cellYield(tile, false)
	if err != nil {
		t.Fatal(err)
	}
	tile.GoodID = ""
	withoutGood, err := inspector.cellYield(tile, false)
	if err != nil || withGood != withoutGood {
		t.Fatal("ResourceRecord became an unsupported cell yield bonus", withGood, withoutGood, err)
	}
}

func TestNativeGoodsPinnedRuntimeCacheReturnsOwnedRecords(t *testing.T) {
	state, _ := nativeGoodsWorldState(t)
	one, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	one.NativeGoods.Records[0].Gold = 999
	one.NativeGoods.MinimumValue = .02
	two, err := rules.CompileRuntime(state.Rules.Definitions, state.Rules.ContentHash)
	if err != nil {
		t.Fatal(err)
	}
	if two.NativeGoods.Records[0].Gold != 3 || two.NativeGoods.MinimumValue != .01 {
		t.Fatal("cached source goods metadata aliases caller", two.NativeGoods)
	}
}

func TestNativeGoodsConstructorRejectsAlreadyRecalculatedEmptyWorld(t *testing.T) {
	state, _ := nativeGoodsWorldState(t)
	state.NativeGoodValues = nil
	state.Pollution = nil
	state.RecalculatedTurn = 1
	if err := InitializeNativeWorldGoods(context.Background(), &state); err == nil {
		t.Fatal("empty callback-completed world gained invented initial goods history")
	}
	if state.NativeGoodValues != nil {
		t.Fatal("rejected history backfill published")
	}
}

func TestNativeGoodsStrictStateRootAndFreshFailureAreAtomic(t *testing.T) {
	state, _ := nativeGoodsWorldState(t)
	raw, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{`"native_good_values":{`, `"native_good_values":null,"native_good_values":{`}, {`"values":[`, `"values":null,"values":[`}, {`"value":0.01`, `"value":0.01,"value":0.02`}} {
		forged := bytes.Replace(raw, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(forged, raw) {
			t.Fatal("test did not alter goods state", change)
		}
		if _, err := DecodeCanonicalStateJSON(forged); err == nil {
			t.Fatal("ambiguous goods source state admitted", change)
		}
	}
	state.NativeGoodValues = nil
	state.Pollution = nil
	state.Tiles[0].GoodID = "UNKNOWN_GOOD"
	before, err := CanonicalStateJSON(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := InitializeNativeWorldGoods(context.Background(), &state); err == nil {
		t.Fatal("unknown actual world good ignored")
	}
	after, err := CanonicalStateJSON(state)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed goods constructor published", err)
	}
}
