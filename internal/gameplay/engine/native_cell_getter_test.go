package engine

import (
	"context"
	"testing"
)

func TestSourceCellObjectsReadsOwnedMixedArrayWithoutMinting(t *testing.T) {
	s, rt := nativeCellObjectsFixture(t)
	if err := insertNativeCellDBImprovement(context.Background(), &s, rt, "t0", "ROAD"); err != nil {
		t.Fatal(err)
	}
	got, err := SourceCellObjects(s, "t0")
	if err != nil || len(got.Objects) != 1 || got.Objects[0].ID != "ROAD" {
		t.Fatal(got, err)
	}
	got.Objects[0].ID = "other"
	if s.Tiles[0].NativeCellObjects.Objects[0].ID != "ROAD" {
		t.Fatal("getter aliases mixed array")
	}
	s.Tiles[0].NativeCellObjects = nil
	if _, err := SourceCellObjects(s, "t0"); err == nil || s.Tiles[0].NativeCellObjects != nil {
		t.Fatal("getter hydrated missing history")
	}
}
