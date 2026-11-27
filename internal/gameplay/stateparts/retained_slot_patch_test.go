package stateparts

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRetainedSlotPatchCandidates(t *testing.T) {
	world := func(slots ...SlotWire) *World {
		f, ok, e := SchedulerSection([]byte(`"native_source_turn":{"scheduler":{"slots":null}}`), slots)
		if !ok || e != nil {
			t.Fatal(e)
		}
		return EncodeWorld([]Section{f})
	}
	row := []byte(`{"nested":[{},"<&>\ufffd"]}`)
	pass, err := EncodeSlotPass(json.RawMessage(row))
	if err != nil {
		t.Fatal(err)
	}
	row[2] = 'X'
	archive := func(tail string, rows ...SlotPass) SlotWire {
		return ArchivedSlot(nil, []SlotWorkField{{Name: "matching_history", History: rows}}, [][]byte{[]byte(tail)})
	}
	a := world(archive(`"v":1`, pass), archive(`"v":2`, pass))
	carried, _ := a.StorageSlot(0)
	b := world(carried, archive(`"v":3`, pass, sealSlotPass([]byte(`null`))))
	wantWorld := `{"native_source_turn":{"scheduler":{"slots":[{"work":{"matching_history":[{"nested":[{},"\u003c\u0026\u003e\ufffd"]}]},"v":1},{"work":{"matching_history":[{"nested":[{},"\u003c\u0026\u003e\ufffd"]},null]},"v":3}]}}}`
	if string(b.Bytes()) != wantWorld {
		t.Fatalf("world: got %s, want %s", b.Bytes(), wantWorld)
	}
	before, after := a.scheduler.changedRows(b.scheduler)
	for _, m := range []string{"archive-slot:0", "pass:0:m:0", "pass:1:m:0"} {
		k := Key{sourceTurnSection, m}
		if _, ok := before[k]; ok {
			t.Fatal("compared retained row", k)
		}
		if _, ok := after[k]; ok {
			t.Fatal("visited retained row", k)
		}
	}
	if _, ok := after[Key{sourceTurnSection, "pass:1:m:1"}]; !ok {
		t.Fatal("lost new row")
	}
	for _, w := range []*World{a, b} {
		raw := w.Bytes()
		if w.Size() != len(raw) || !w.HasUTF8RepairEscape() || !w.ValidJSON() || !bytes.Contains(raw, []byte(`"nested"`)) {
			t.Fatal(string(raw))
		}
	}
	other, _ := b.StorageSlot(1)
	reordered := world(other, carried)
	cold, e := ReadWorld(reordered.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	for _, w := range []*World{a, world(), reordered, cold, world(PlainSlot([]byte(`null`)), archive(`"v":3`, sealSlotPass([]byte(`{"other":1}`))))} {
		for _, pair := range [][2]*World{{w, b}, {b, w}} {
			old, next := pair[0], pair[1]
			p, e := old.PatchJSON(next)
			q, qe := DiffRaw(old.Bytes(), next.Bytes())
			want, _ := json.Marshal(q)
			if e != nil || qe != nil || !sameValue(p, want) {
				t.Fatal(string(p), string(want), e, qe)
			}
		}
	}
}

func TestRetainedSlotManifestUsesOnlyItsStoredMemberKeys(t *testing.T) {
	s := ArchivedSlot(nil, []SlotWorkField{{Name: "matching_history", History: []SlotPass{sealSlotPass([]byte(`null`))}}}, nil).seal(2)
	original := s.memberKeys(2)
	carried := s.indexRows(2, Document{})
	moved := s.memberKeys(1)
	if &original[0] != &carried[0] || moved[0] != "archive-slot:1" || moved[1] != "pass:1:m:0" || original[1] != "pass:2:m:0" {
		t.Fatal(original, carried, moved)
	}
}

func TestFrozenPassNestingMatchesCompleteWorld(t *testing.T) {
	for _, depth := range []int{0, 9991, 9992, 9993, 9994, 10001} {
		row := append(bytes.Repeat([]byte{'['}, depth), []byte(`"[\\\"{"`)...)
		row = append(row, bytes.Repeat([]byte{']'}, depth)...)
		slot := ArchivedSlot(nil, []SlotWorkField{{Name: "human_sort_history", History: []SlotPass{sealSlotPass(row)}}}, nil)
		field, ok, e := SchedulerSection([]byte(`"native_source_turn":{"scheduler":{"slots":null}}`), []SlotWire{slot})
		if e != nil || !ok {
			t.Fatal(e)
		}
		w := EncodeWorld([]Section{field})
		want := json.Valid(w.Bytes())
		if w.ValidJSON() != want || w.Size() != len(w.Bytes()) {
			t.Fatalf("depth %d: segmented=%t want %t", depth, w.ValidJSON(), want)
		}
	}
}

func BenchmarkUnmatchedSchedulerSlotRows(b *testing.B) {
	records := make([]RecordWire, 64)
	for i := range records {
		records[i] = RecordWire{[]byte(`null`)}
	}
	slot := ArchivedSlot(nil, []SlotWorkField{{Name: "matching_history", Records: records}}, nil).seal(0)
	empty := &storedScheduler{}
	full := &storedScheduler{slots: []*storedSlot{slot}}
	for _, tc := range []struct {
		name      string
		old, next *storedScheduler
	}{{"added", empty, full}, {"deleted", full, empty}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				tc.old.changedRows(tc.next)
			}
		})
	}
}
