package stateparts

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestMovementPatchContainsOnlyChangedUnits(t *testing.T) {
	before := []byte(`{"revision":1,"tiles":[{"id":"a","kind":"land"},{"id":"b","kind":"sea"}],"units":[{"id":"u1","tile":"a"},{"id":"u2","tile":"a"},{"id":"u3","tile":"a"}],"rules":{"hash":"abc"}}`)
	after := []byte(`{"revision":2,"tiles":[{"id":"a","kind":"land"},{"id":"b","kind":"sea"}],"units":[{"id":"u1","tile":"b"},{"id":"u2","tile":"b"},{"id":"u3","tile":"a"}],"rules":{"hash":"abc"}}`)
	a, e := Split(before)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Split(after)
	if e != nil {
		t.Fatal(e)
	}
	p := Diff(a, b)
	if len(p.Delete) != 0 || len(p.Set) != 3 {
		t.Fatal(p)
	}
	for _, row := range p.Set {
		if row.Section != "revision" && (row.Section != "units" || row.Member != "id:u1" && row.Member != "id:u2") {
			t.Fatal("unexpected write", row)
		}
	}
}
func TestPatchIgnoresPostgresObjectOrderingAndSpacing(t *testing.T) {
	a, err := Split([]byte(`{"tiles": [{"y": 2, "x": 3,"id": "one"}],"counter":9223372036854775806}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Split([]byte(`{"counter":9223372036854775807,"tiles":[{"id":"one","x":3,"y":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	p := Diff(a, b)
	if len(p.Set) != 1 || p.Set[0].Section != "counter" {
		t.Fatal(p)
	}
}

func TestPartsRoundTripAndDelete(t *testing.T) {
	a, e := Split([]byte(`{"tiles":[{"id":"x"},{"id":"y"}],"units":[],"cities":null,"future":{"v":1}}`))
	if e != nil {
		t.Fatal(e)
	}
	b, e := Split([]byte(`{"tiles":[{"id":"y"}],"units":null,"cities":[],"items":[1,"v"]}`))
	if e != nil {
		t.Fatal(e)
	}
	patch := Diff(a, b)
	for _, r := range patch.Delete {
		delete(a, r)
	}
	for _, r := range patch.Set {
		a[r.Key] = r.Value
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("incomplete patch")
	}
	if !json.Valid(b[Key{"tiles", ""}].JSON) {
		t.Fatal("missing collection order")
	}
	got, err := Join(b)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Split(got)
	if err != nil || !reflect.DeepEqual(again, b) {
		t.Fatal("failed to restore all members", err)
	}
	delete(b, Key{"tiles", "id:y"})
	if _, err := Join(b); err == nil {
		t.Fatal("restored incomplete manifest")
	}
	if _, deleted := a[Key{"tiles", "id:x"}]; deleted {
		t.Fatal("removed tile still present")
	}
}
