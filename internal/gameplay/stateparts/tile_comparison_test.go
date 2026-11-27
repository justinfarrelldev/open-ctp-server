package stateparts

import (
	"encoding/json"
	"testing"
)

func TestIndexedTileComparisonNeverReordersRepairedKeys(t *testing.T) {
	a, b := []byte("{\"\xff\":1,\"\xfe\":2}"), []byte("{\"\xfe\":2,\"\xff\":1}")
	if sameValue(a, b) || sameIndexedTileValue(a, b, 0) {
		t.Fatal("reordered members whose names repair to the same key")
	}
}

func FuzzIndexedTileComparison(f *testing.F) {
	f.Add(`{"b":[1,2],"a":3}`, `{"a": 3, "b": [1, 2]}`)
	f.Fuzz(func(t *testing.T, a, b string) {
		x, y := []byte(a), []byte(b)
		if json.Valid(x) && json.Valid(y) && sameIndexedTileValue(x, y, 0) && !sameValue(x, y) {
			t.Fatalf("unsound equality %q vs %q", a, b)
		}
	})
}

func TestPostgresIndexedTileValueComparison(t *testing.T) {
	before := []byte(`{"x": 4, "id": "t", "obj": {"a": true, "list": [0, 2]}}`)
	after := []byte(`{"obj":{"list":[0,2],"a":true},"id":"t","x":4}`)
	x, y := &tileRows{ends: []int{1 + len(before)}, ids: []string{"t"}, separatorSpace: 1}, &tileRows{ends: []int{1 + len(after)}, ids: []string{"t"}}
	a, b := Document{}, Document{}
	if !indexedTileChanges(a, b, append([]byte{'['}, before...), append([]byte{'['}, after...), x, y) || len(a)+len(b) != 0 {
		t.Fatal("queued identical indexed tile for general JSON diff")
	}
	for _, v := range []string{`{"obj":{"list":[2,0],"a":true},"id":"t","x":4}`, `{"obj":{"list":[0,2],"a":true},"id":"t","x":4.0}`, `{"obj":{"list":[0,2],"a":true},"id":"t","x":4,"x":1}`, `{"obj":{"list":[0,2],"a":true},"id":"t","y":4}`} {
		a, b = Document{}, Document{}
		y.ends[0] = 1 + len(v)
		if !indexedTileChanges(a, b, append([]byte{'['}, before...), append([]byte{'['}, v...), x, y) || len(b) != 1 {
			t.Fatal(v)
		}
	}
}
