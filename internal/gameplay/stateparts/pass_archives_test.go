package stateparts

import (
	"encoding/json"
	"testing"
)

// A pass is appended to history in place; it must not be deleted and
// reinserted just because the slot now calls it historical.
func TestPassArchivePositionsSurviveRetirement(t *testing.T) {
	a := `{"work":{"matching":{"id":2},"matching_history":[{"id":1}],"human_sort":{"id":3}},"goals":[]}`
	b := `{"work":{"matching_history":[{"id":1},{"id":2}],"human_sort_history":[{"id":3}],"matching":{"id":4}},"goals":[]}`
	build := func(raw string) (Document, []string, []json.RawMessage) {
		t.Helper()
		s, err := splitPassArchives(json.RawMessage(raw))
		if err != nil || s == nil {
			t.Fatal("expected decomposed archive", err)
		}
		d := Document{}
		keys := s.appendRows(d, 7, nil)
		var vals []json.RawMessage
		for _, k := range keys {
			vals = append(vals, d[Key{sourceTurnSection, k}].JSON)
		}
		out, n, err := joinPassArchives(7, keys, vals)
		if err != nil || n != len(keys) || !sameValue(out, []byte(raw)) {
			t.Fatalf("round trip: %d %v %s", n, err, out)
		}
		return d, keys, vals
	}
	old, _, _ := build(a)
	next, keys, vals := build(b)
	p := Diff(old, next)
	if len(p.Delete) != 0 || len(p.Set) != 2 || p.Set[0].Member != "archive-slot:7" || p.Set[1].Member != "pass:7:m:2" {
		t.Fatalf("retired pass rewritten: %+v", p)
	}
	for _, bad := range [][]string{keys[:len(keys)-1], append([]string{"archive-slot:8"}, keys[1:]...), append([]string{keys[0], keys[2], keys[1]}, keys[3:]...)} {
		if _, _, e := joinPassArchives(7, bad, vals[:len(bad)]); e == nil {
			t.Fatal("accepted invalid manifest", bad)
		}
	}
	for _, bad := range []string{`[{},0,0]`, `[{"work":{}},9223372036854775807,0]`, `[{"work":{}},-9223372036854775808,0]`, `[{"work":{}},null,1]`, `[{"work":{"matching":null}},-3,1]`} {
		v := append([]json.RawMessage(nil), vals...)
		v[0] = json.RawMessage(bad)
		if _, _, e := joinPassArchives(7, keys, v); e == nil {
			t.Fatal("accepted invalid archive", bad)
		}
	}
}
func TestPassArchivesPreserveUnselectedJSON(t *testing.T) {
	for _, s := range []string{`null`, `[]`, `{}`, `{"work":null}`, `{"work":{"matching_history":[],"matching":null,"human_sort_history":"legacy"}}`} {
		if x, e := splitPassArchives([]byte(s)); e != nil || x != nil {
			t.Fatal("unnecessarily transformed", s, e)
		}
	}
	for _, raw := range []string{`{"work":{"matching":null,"matching_history":[null,9007199254740993],"human_sort_history":[]}}`, `{"work":{"matching_history":false,"matching":{"extra":true},"x":{"z":1}}}`} {
		x, e := splitPassArchives([]byte(raw))
		if x == nil || e != nil {
			t.Fatal(raw, e)
		}
		d := Document{}
		ks := x.appendRows(d, 0, nil)
		var vs []json.RawMessage
		for _, k := range ks {
			vs = append(vs, d[Key{sourceTurnSection, k}].JSON)
		}
		got, n, e := joinPassArchives(0, ks, vs)
		if e != nil || n != len(ks) || !sameValue(got, []byte(raw)) {
			t.Fatal(string(got), e)
		}
	}
}
