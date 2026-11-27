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
