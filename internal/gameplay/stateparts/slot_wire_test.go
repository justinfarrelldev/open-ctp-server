package stateparts

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestArchivedWireRetainsIndependentFragments(t *testing.T) {
	current := []byte(`{"id":2}`)
	goal := []byte(`"goals":["q"]`)
	// Deliberately emit the current record before its predecessor. Storage
	// position follows history order, independently of JSON member order.
	s := ArchivedSlot([][]byte{[]byte(`"initial":null`)}, []SlotWorkField{{Name: "matching", Records: []RecordWire{{current}}}, {Field: []byte(`"squads":[]`)}, {Name: "matching_history", Records: []RecordWire{{[]byte(`nu`), []byte(`ll`)}}}}, [][]byte{goal})
	field, ok, e := SchedulerSection([]byte(`"native_source_turn":{"scheduler":{"slots":null}}`), []SlotWire{s})
	if e != nil || !ok {
		t.Fatal(e)
	}
	w := EncodeWorld([]Section{field})
	expected := `{"native_source_turn":{"scheduler":{"slots":[{"initial":null,"work":{"matching":{"id":2},"squads":[],"matching_history":[null]},"goals":["q"]}]}}}`
	if string(w.Bytes()) != expected {
		t.Fatal(string(w.Bytes()))
	}
	current[6] = '9'
	goal[10] = 'x'
	d, e := Split([]byte(expected))
	if e != nil {
		t.Fatal(e)
	}
	if p := Diff(d, w.schedulerRows); len(p.Set)+len(p.Delete) != 0 {
		t.Fatal("archive aliased input or reordered rows", p)
	}
	v := w.schedulerRows[Key{sourceTurnSection, "pass:0:m:1"}]
	if !json.Valid(v.JSON) || !bytes.Equal(v.JSON, []byte(`{"id":2}`)) {
		t.Fatal(string(v.JSON))
	}
}

func TestSortShellSkipsOnlyWriterOwnedField(t *testing.T) {
	sort, e := EncodeSlotSort("abc")
	if e != nil {
		t.Fatal(e)
	}
	world := func(prefix, suffix string, sort *SlotSort) *World {
		slot := ArchivedSlot([][]byte{[]byte(prefix)}, []SlotWorkField{{Sort: sort}, {Name: "matching", Records: []RecordWire{{[]byte("{}")}}}}, [][]byte{[]byte(suffix)})
		f, ok, e := SchedulerSection([]byte(`"native_source_turn":{"scheduler":{"slots":null}}`), []SlotWire{slot})
		if !ok || e != nil {
			t.Fatal(e)
		}
		return EncodeWorld([]Section{f})
	}
	a := world(`"p":1`, `"s":1`, sort)
	k := Key{sourceTurnSection, archiveSlotKey(0)}
	for _, tc := range []struct {
		p, s string
		want bool
	}{{`"p":1`, `"s":1`, true}, {`"p":2`, `"s":1`, false}, {`"p":1`, `"s":2`, false}} {
		b := world(tc.p, tc.s, sort)
		if got := a.sameSortShell(b, k); got != tc.want {
			t.Fatal(tc, got)
		}
		hot, e := a.PatchJSON(b)
		cold, err := DiffRaw(a.Bytes(), b.Bytes())
		raw, _ := json.Marshal(cold)
		if e != nil || err != nil || !sameValue(raw, hot) {
			t.Fatalf("hot=%s cold=%s errors=%v/%v", hot, raw, e, err)
		}
	}
	other, _ := EncodeSlotSort("abc")
	if a.sameSortShell(world(`"p":1`, `"s":1`, other), k) {
		t.Fatal("independent writer seal")
	}
}

func TestIndexedIdenticalSchedulerUsesEnvelopeFrontier(t *testing.T) {
	key := Key{sourceTurnSection, archiveSlotKey(0)}
	doc := Document{key: Value{JSON: []byte(`[{},0,0]`)}}
	m := map[string]rawSection{sourceTurnSection: []byte(`{}`)}
	visits := 0
	patch, err := diffSectionsExcept(m, m, doc, doc, nil, nil, nil, func(k Key) bool { visits++; return k == key })
	if err != nil || visits != 1 || len(patch.Set)+len(patch.Delete) != 0 {
		t.Fatal(visits, patch, err)
	}
}
