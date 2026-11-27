package stateparts

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSuccessorOwnsOnlyChangedFields(t *testing.T) {
	type cell struct {
		ID string `json:"id"`
	}
	cells := []cell{{"a"}, {"b"}}
	id := func(c *cell) string { return c.ID }
	tiles, err := EncodeTileSection(cells, id)
	if err != nil {
		t.Fatal(err)
	}
	rules := FreezeSection("rules", []byte(`"rules":{"rule":1}`))
	rev := Section{Name: "revision", Field: []byte(`"revision":1`)}
	a := EncodeWorld([]Section{rules, tiles, rev})
	tiles, err = EncodeTileSectionFrom(cells, id, a, func(int) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	rev.Field[len(rev.Field)-1] = '2'
	b := EncodeWorldFrom([]Section{rules, tiles, rev}, a)
	rev.Field[len(rev.Field)-1] = '3'
	for _, name := range []string{"rules", "tiles"} {
		if &a.sections[name][0] != &b.sections[name][0] {
			t.Fatalf("copied unchanged %s", name)
		}
	}
	for i, w := range []*World{a, b} {
		raw := w.Bytes()
		if !w.ValidJSON() || !json.Valid(raw) || len(raw) != w.Size() || raw[len(raw)-2] != byte('1'+i) {
			t.Fatal(string(raw))
		}
		raw[0] = 'x'
		if w.Bytes()[0] != '{' {
			t.Fatal("mutable world bytes")
		}
	}
	p, e := a.PatchJSON(b)
	if e != nil || bytes.Contains(p, []byte(`tiles`)) || !bytes.Contains(p, []byte(`revision`)) {
		t.Fatal(string(p), e)
	}
}
