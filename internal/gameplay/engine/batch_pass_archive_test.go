package engine

import (
	"bytes"
	"encoding"
	"encoding/json"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/stateparts"
	"math"
	"reflect"
	"testing"
)

func TestBatchArchiveWriterWireContract(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[*NativeSourceSchedulerSlot](), reflect.TypeFor[*NativeSourceSchedulerWork]()} {
		if typ.Implements(reflect.TypeFor[json.Marshaler]()) || typ.Implements(reflect.TypeFor[encoding.TextMarshaler]()) {
			t.Fatalf("%s no longer uses struct encoding", typ)
		}
	}
	for name, tag := range map[string]string{"Matching": "matching,omitempty", "MatchingHistory": "matching_history,omitempty", "HumanSort": "human_sort,omitempty", "HumanSortHistory": "human_sort_history,omitempty"} {
		f, ok := reflect.TypeFor[NativeSourceSchedulerWork]().FieldByName(name)
		if !ok || f.Tag.Get("json") != tag {
			t.Fatalf("%s archive field contract changed", name)
		}
	}
	slot := NativeSourceSchedulerSlot{Work: &NativeSourceSchedulerWork{MatchingHistory: fixtureMatchingHistory(nil, &NativeSourceMatchingPass{Digest: "invalid\xff"}), HumanSort: &NativeSourceHumanSort{Digest: "<&>"}}, NewGoals: []NativeSourceGoal{}}
	turn := NativeSourceTurnState{Scheduler: &NativeSourceSchedulerState{Slots: []NativeSourceSchedulerSlot{slot}}}
	section, ok, err := batchSchedulerSection(&turn, nil)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	whole, err := json.Marshal(struct {
		Turn *NativeSourceTurnState `json:"native_source_turn"`
	}{&turn})
	if err != nil || !bytes.Equal(whole, stateparts.EncodeWorld([]stateparts.Section{section}).Bytes()) {
		t.Fatal("wire mismatch", err)
	}
	n := math.NaN()
	slot.Goals = []NativeSourceGoal{{SettlementValue: &n}}
	_, want := json.Marshal(&slot)
	_, got := batchSlotWire(&slot, nil)
	if want == nil || got == nil || want.Error() != got.Error() {
		t.Fatal("marshal errors differ", want, got)
	}
}

func TestBatchSchedulerArchivesMatchColdRows(t *testing.T) {
	s := capturedBatchState(t)
	turn := s.NativeSourceTurn
	// Exercise the actual storage writer on input with a nested human Sort
	// and historical/current robot passes, then compare to the cold splitter.
	sec, ok, err := batchSchedulerSection(turn, nil)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	w := stateparts.EncodeWorld([]stateparts.Section{sec})
	ordinary, err := json.Marshal(struct {
		Turn *NativeSourceTurnState `json:"native_source_turn"`
	}{turn})
	if err != nil || !bytes.Equal(w.Bytes(), ordinary) {
		t.Fatal("changed canonical scheduler wire", err)
	}
	empty, err := stateparts.ReadWorld([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := empty.PatchJSON(w)
	if err != nil {
		t.Fatal(err)
	}
	var patch stateparts.Patch
	if err = json.Unmarshal(raw, &patch); err != nil {
		t.Fatal(err)
	}
	doc, err := stateparts.Split(ordinary)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc) != len(patch.Set) {
		t.Fatalf("warm rows %d cold %d", len(patch.Set), len(doc))
	}
	var archived bool
	warm := stateparts.Document{}
	for _, r := range patch.Set {
		if _, ok := doc[r.Key]; !ok {
			t.Fatal("unknown key", r.Key)
		}
		warm[r.Key] = r.Value
		if r.Member == "pass:1:h:0" {
			archived = true
		}
	}
	if !archived {
		t.Fatal("human Sort was not stored at stable pass position")
	}
	if d := stateparts.Diff(doc, warm); len(d.Set)+len(d.Delete) != 0 {
		t.Fatal("warm rows differ from cold projection")
	}
}
