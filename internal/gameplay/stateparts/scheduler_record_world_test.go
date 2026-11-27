package stateparts

import (
	"bytes"
	"encoding/json"
	"testing"
)

// The section also accepts headers from callers. A marker in an unrelated
// nested object must not cause the segmented syntax check to undercount depth.
func TestSegmentedSlotDepthMatchesDocument(t *testing.T) {
	field := []byte(`"native_source_turn":{"extra":{"x":{"slots":null}},"scheduler":{"slots": null}}`)
	row := append(bytes.Repeat([]byte{'['}, 9996), '0')
	row = append(row, bytes.Repeat([]byte{']'}, 9996)...)
	s, ok, err := SchedulerSection(field, []SlotWire{PlainSlot(row)})
	if err != nil || !ok {
		t.Fatal(err)
	}
	w := EncodeWorld([]Section{s})
	if w.ValidJSON() != json.Valid(w.Bytes()) {
		t.Fatal("segmented validation lost actual insertion depth")
	}
}

func TestPublishedSlotRecordOwnsDurableRows(t *testing.T) {
	row := []byte(`{"old":1}`)
	slot := ArchivedSlot(nil, []SlotWorkField{{Name: "matching", Records: []RecordWire{{row}}}}, nil)
	build := func(s SlotWire, rev string) *World {
		f, ok, e := SchedulerSection([]byte(`"native_source_turn":{"generation":`+rev+`,"scheduler":{"slots":null}}`), []SlotWire{s})
		if e != nil || !ok {
			t.Fatal(e)
		}
		return EncodeWorld([]Section{f})
	}
	a := build(slot, "1")
	saved, ok := a.StorageSlot(0)
	if !ok {
		t.Fatal("missing stored record")
	}
	row[2] = 'X'
	b := build(saved, "2")
	key := Key{sourceTurnSection, "pass:0:m:0"}
	if &a.schedulerDocument()[key].JSON[0] != &b.schedulerDocument()[key].JSON[0] {
		t.Fatal("copied retained pass")
	}
	if !bytes.Contains(b.Bytes(), []byte(`"old":1`)) || !b.ValidJSON() || b.Size() != len(b.Bytes()) {
		t.Fatal("wrong successor bytes")
	}
	p, err := a.PatchJSON(b)
	q, e := DiffRaw(a.Bytes(), b.Bytes())
	oracle, _ := json.Marshal(q)
	if err != nil || e != nil || !sameValue(p, oracle) {
		t.Fatal(string(p), string(oracle), err, e)
	}
}
