package stateparts

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSchedulerSlotWritesAndReconstruction(t *testing.T) {
	before := []byte(`{"native_source_turn":{"stage":"s","scheduler":{"x":1,"slots":[{"goals":[]},null,{"goals":[1]}]}}}`)
	after := []byte(`{"native_source_turn":{"stage":"s","scheduler":{"x":1,"slots":[{"goals":[]},null,{"goals":[2]}]}}}`)
	p, e := DiffRaw(before, after)
	if e != nil || len(p.Delete) != 0 || len(p.Set) != 1 || p.Set[0].Key != (Key{"native_source_turn", "slot:2"}) {
		t.Fatalf("unrelated source write: %+v, %v", p, e)
	}
	for _, raw := range [][]byte{before, after, []byte(`{"native_source_turn":{ "scheduler": {"slots":[]} }}`), []byte(`{"native_source_turn":{"scheduler":null}}`), []byte(`{"native_source_turn":{"scheduler":{"slots":null}}}`)} {
		d, e := Split(raw)
		if e != nil {
			t.Fatal(e)
		}
		got, e := Join(d)
		if e != nil || !sameValue(raw, got) {
			t.Fatal(string(got), e)
		}
		if d[Key{"native_source_turn", ""}].Manifest {
			delete(d, Key{"native_source_turn", "header"})
			if _, e := Join(d); e == nil {
				t.Fatal("accepted missing header")
			}
		}
	}
	a, _ := Split(before)
	b, _ := Split(after)
	if !reflect.DeepEqual(p, Diff(a, b)) {
		t.Fatal("raw and cold differ")
	}
	if !json.Valid(p.Set[0].JSON) {
		t.Fatal("invalid slot")
	}
}

func TestAdmittedSchedulerSectionsOwnTheirSlotRows(t *testing.T) {
	field := []byte(`"native_source_turn":{"stage":"s","scheduler":{"slots":null,"meta":4}}`)
	raw := []byte(`{"goals":[1]}`)
	slots := []SlotWire{PlainSlot(raw), PlainSlot([]byte(`null`))}
	section, ok, err := SchedulerSection(field, slots)
	if err != nil || !ok {
		t.Fatal(err)
	}
	old := EncodeWorld([]Section{section})
	raw[10] = '2'
	next := EncodeWorld([]Section{section})
	if len(old.schedulerDocument()) != 4 || len(next.schedulerDocument()) != 4 {
		t.Fatal("missing exact admitted slot windows")
	}
	got, e := old.PatchJSON(next)
	if e != nil {
		t.Fatal(e)
	}
	want, e := DiffRaw(old.Bytes(), next.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	expected, _ := json.Marshal(want)
	if len(want.Set) != 1 || want.Set[0].Member != "slot:0" || string(got) != string(expected) {
		t.Fatal(string(got), string(expected))
	}
	if _, ok, _ := SchedulerSection([]byte(`"native_source_turn":{"x":{"slots":null},"scheduler":{"slots":null}}`), slots); ok {
		t.Fatal("ambiguous splice")
	}
}
