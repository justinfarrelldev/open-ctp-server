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

func TestSchedulerSectionOwnsHeaderAcrossWorldPublication(t *testing.T) {
	field := func(generation byte) []byte {
		return []byte(`"native_source_turn":{"generation":` + string(generation) + `,"scheduler":{"slots":null}}`)
	}
	section := func(raw []byte, slots ...SlotWire) Section {
		t.Helper()
		s, ok, err := SchedulerSection(raw, slots)
		if !ok || err != nil {
			t.Fatal(ok, err)
		}
		return s
	}
	world := func(s Section) *World { return EncodeWorld([]Section{s}) }
	one, two := world(section(field('1'))), world(section(field('2')))
	archived := world(section(field('1'), ArchivedSlot(nil, []SlotWorkField{{Name: "matching", Records: []RecordWire{{[]byte(`{"id":1}`)}}}}, nil)))
	for _, alias := range []string{"constructor", "section"} {
		t.Run(alias, func(t *testing.T) {
			raw := field('1')
			s := section(raw)
			view := raw
			if alias == "section" {
				if s.Field == nil { // Opaque sections have no writable header; even a replacement Field must not override it.
					s.Field = field('1')
				}
				view = s.Field
			}
			i := bytes.IndexByte(view, '1')
			view[i] = '2'
			published := world(s)
			view[i] = '3'
			for _, tc := range []struct {
				a, b          *World
				sets, deletes int
			}{
				{two, published, 1, 0},      // real header change
				{one, published, 0, 0},      // equal canonical bytes
				{published, archived, 3, 0}, // manifest, envelope and pass
				{archived, published, 1, 2}, // updated manifest, removed rows
			} {
				got, err := tc.a.PatchJSON(tc.b)
				p, e := DiffRaw(tc.a.Bytes(), tc.b.Bytes())
				want, marshalErr := json.Marshal(p)
				if err != nil || e != nil || marshalErr != nil || !sameValue(got, want) {
					t.Fatalf("patch %s -> %s: got %s, want %s (%v, %v, %v)", tc.a.Bytes(), tc.b.Bytes(), got, want, err, e, marshalErr)
				}
				if len(p.Set) != tc.sets || len(p.Delete) != tc.deletes {
					t.Fatalf("unexpected control patch: %s", want)
				}
			}
			if !bytes.Equal(published.Bytes(), one.Bytes()) || !bytes.Equal(world(s).Bytes(), one.Bytes()) {
				t.Fatal("scheduler header changed through", alias)
			}
		})
	}
}
