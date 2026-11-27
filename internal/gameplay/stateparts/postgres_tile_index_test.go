package stateparts

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPostgresTileIndexIsComparisonOnly(t *testing.T) {
	type tile struct {
		ID string `json:"id"`
		N  int    `json:"n"`
	}
	d := Document{Key{"tiles", ""}: {Manifest: true, JSON: json.RawMessage(`["id:a", "id:b"]`)}, Key{"tiles", "id:a"}: {JSON: json.RawMessage(`{"n": 1, "id": "a"}`)}, Key{"tiles", "id:b"}: {JSON: json.RawMessage(`{"n": 2, "id": "b"}`)}}
	w, err := ReadPostgresWorld(d)
	if err != nil {
		t.Fatal(err)
	}
	if w.comparisonTiles() == nil || w.tiles != nil {
		t.Fatal("restore needs a comparison index, not a canonical writer index")
	}
	old := w.Bytes()
	oracle, err := ReadWorld(old)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range d {
		v.JSON[0] = '!'
	}
	for i, id := range []string{"a", "b"} {
		if raw := w.comparisonTiles().row(w.sections["tiles"], i); !bytes.HasPrefix(raw, []byte(`{"n": `)) {
			t.Fatalf("offset for %s: %q", id, raw)
		}
	}
	next, err := EncodeTileSectionFrom([]tile{{"a", 1}, {"b", 3}}, func(t *tile) string { return t.ID }, w, func(int) bool { t.Fatal("postgres comparison rows cannot supply canonical output"); return true })
	if err != nil {
		t.Fatal(err)
	}
	after := EncodeWorld([]Section{next})
	got, err := w.PatchJSON(after)
	want, e := oracle.PatchJSON(after)
	if e != nil || err != nil || !bytes.Equal(got, want) {
		t.Fatal(string(got), string(want), e, err)
	}
}
func TestPostgresTileIndexRejectsMismatchedLogicalKeys(t *testing.T) {
	for _, bad := range []string{`{"ID":"a"}`, `{"id":"b"}`, `{"id":null}`} {
		d := Document{Key{"tiles", ""}: {Manifest: true, JSON: json.RawMessage(`["id:a"]`)}, Key{"tiles", "id:a"}: {JSON: json.RawMessage(bad)}}
		w, err := ReadPostgresWorld(d)
		if err != nil || w.comparisonTiles() != nil {
			t.Fatal(bad, err)
		}
	}
}
