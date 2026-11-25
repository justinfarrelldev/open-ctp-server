package engine

import (
	"reflect"
	"testing"
)

func TestOwnedCellObjectInventoryCopy(t *testing.T) {
	p := &NativeCellObjects{Version: "version", RulesHash: "hash", TileID: "tile-5-4", Objects: []NativeCellObject{{ID: "good", Kind: "good"}}}
	src := reflect.ValueOf(p)
	want, err := jsonCodecCopy(src)
	if err != nil {
		t.Fatal(err)
	}
	got, err := copyJSONValue(src)
	if err != nil || !reflect.DeepEqual(want.Interface(), got.Interface()) {
		t.Fatal(got, err)
	}
	got.Interface().(*NativeCellObjects).Objects[0].ID = "changed"
	if p.Objects[0].ID != "good" {
		t.Fatal("borrowed roster")
	}
	if n := testing.AllocsPerRun(50, func() {
		if _, e := copyJSONValue(src); e != nil {
			panic(e)
		}
	}); n > 10 {
		t.Fatalf("typed inventory copy allocated %.0f times", n)
	}
	p.Objects = nil
	if _, e := copyJSONValue(src); e == nil {
		t.Fatal("accepted null required roster")
	}
}
