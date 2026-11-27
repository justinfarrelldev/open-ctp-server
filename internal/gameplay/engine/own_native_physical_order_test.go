package engine

import (
	"fmt"
	"testing"
)

func TestOwnNativePhysicalOrderDoesNotIndexUnoccupiedTiles(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "mine", "player-a", "t0", 0)
	bytesPerRead := func(state State) int64 {
		return testing.Benchmark(func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				out, err := OwnNativePhysicalOrder(state, "player-a")
				if err != nil || out == nil || len(out.Cells) != 1 || len(out.Cells[0].UnitIDs) != 1 || out.Cells[0].UnitIDs[0] != "mine" {
					b.Fatalf("owner projection: %+v, %v", out, err)
				}
			}
		}).AllocedBytesPerOp()
	}
	small := bytesPerRead(s)
	for i := 0; i < 9800; i++ {
		s.Tiles = append(s.Tiles, Tile{ID: fmt.Sprintf("z%05d", i), X: i + 2, Terrain: TerrainPlains})
	}
	large := bytesPerRead(s)
	// No new occupants. A cell getter needs an index of the tile IDs,
	// but an actor observation should allocate only for roster membership.
	t.Logf("owner read: %d bytes/op on two tiles, %d with 9,800 more", small, large)
	if large-small > 16<<10 {
		t.Fatalf("owner read grew with unoccupied tiles: %d -> %d bytes/op", small, large)
	}
}

func TestOwnNativePhysicalOrderRejectsForeignCellBeforeUnknownViewer(t *testing.T) {
	s := nativePhysicalOrderFixture(t)
	if err := InitializeNativePhysicalOrder(&s); err != nil {
		t.Fatal(err)
	}
	appendPhysicalUnit(t, &s, "foreign", "player-b", "t1", 0)
	s.NativePhysicalOrder.Cells[0].TileID = "missing"
	_, cold := PrepareSourcePhysicalRosters(s)
	if cold == nil || cold.Error() != "invalid physical cell roster key/array/capacity" {
		t.Fatalf("foreign cell not rejected: %v", cold)
	}
	for _, actor := range []string{"player-a", "unknown"} {
		got, err := OwnNativePhysicalOrder(s, actor)
		if err == nil || got != nil || err.Error() != cold.Error() {
			t.Fatalf("%s: projection %+v, error %v vs %v", actor, got, err, cold)
		}
	}
}
