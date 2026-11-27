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
	if p := Diff(d, w.schedulerDocument()); len(p.Set)+len(p.Delete) != 0 {
		t.Fatal("archive aliased input or reordered rows", p)
	}
	v := w.schedulerDocument()[Key{sourceTurnSection, "pass:0:m:1"}]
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
	for _, tc := range []struct {
		p, s string
		want bool
	}{{`"p":1`, `"s":1`, true}, {`"p":2`, `"s":1`, false}, {`"p":1`, `"s":2`, false}} {
		b := world(tc.p, tc.s, sort)
		if got := a.scheduler.slots[0].sameSortShell(b.scheduler.slots[0]); got != tc.want {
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
	if a.scheduler.slots[0].sameSortShell(world(`"p":1`, `"s":1`, other).scheduler.slots[0]) {
		t.Fatal("independent writer seal")
	}
}

// A shared slot needs no archive candidates even if the scheduler header
// changes. More importantly, neither side needs a full row document first.
func TestIndexedIdenticalSchedulerSkipsEnvelopeComparison(t *testing.T) {
	slot := ArchivedSlot(nil, []SlotWorkField{{Name: "matching", Records: []RecordWire{{[]byte(`{}`)}}}}, nil).seal(0)
	a := storedScheduler{header: []byte(`{"rev":1}`), slots: []*storedSlot{slot}}
	b := a
	b.header = []byte(`{"rev":2}`)
	old, next := a.changedRows(&b)
	if len(old) != 1 || len(next) != 1 || string(next[Key{sourceTurnSection, "header"}].JSON) != `{"rev":2}` {
		t.Fatal(old, next)
	}
}

// Seven archived slots, each with a large Sort and 64 detached matching rows.
// Construct both worlds outside the timer: only PatchJSON is under measurement.
func BenchmarkSchedulerSortPatchJSON(b *testing.B) {
	payload := bytes.Repeat([]byte{17}, 128<<10)
	field := func() *SlotSort {
		s, err := EncodeSlotSort(payload)
		if err != nil {
			b.Fatal(err)
		}
		return s
	}
	records := make([]RecordWire, 64)
	for i := range records {
		records[i] = RecordWire{[]byte(`{"id":1}`)}
	}
	world := func(s *SlotSort, changed bool) *World {
		slots := make([]SlotWire, 7)
		for i := range slots {
			tail := `"flag":0`
			if changed && i == 6 {
				tail = `"flag":1`
			}
			slots[i] = ArchivedSlot(nil, []SlotWorkField{{Sort: s}, {Name: "matching_history", Records: records}}, [][]byte{[]byte(tail)})
		}
		f, ok, err := SchedulerSection([]byte(`"native_source_turn":{"scheduler":{"slots":null}}`), slots)
		if err != nil || !ok {
			b.Fatal(err)
		}
		return EncodeWorld([]Section{f})
	}
	shared := field()
	base := world(shared, false)
	for _, tc := range []struct {
		name string
		next *World
	}{{"shared", world(shared, false)}, {"fresh", world(field(), false)}, {"changed-slot", world(shared, true)}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := base.PatchJSON(tc.next); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
