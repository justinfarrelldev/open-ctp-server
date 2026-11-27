package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestHumanSortCheckpointWriter(t *testing.T) {
	j := newBatchPassWireJournal(nil)
	h := &NativeSourceHumanSort{Digest: "same", Checkpoint: freezePassCheckpoint(bytes.Repeat([]byte{255}, 8192))}
	check := func() {
		t.Helper()
		got, err := marshalBatchPass(reflect.ValueOf(h), j)
		want, e := json.Marshal(h)
		if e != nil || err != nil || !bytes.Equal(bytes.Join(got, nil), want) {
			t.Fatal("canonical mismatch", err, e)
		}
	}
	check()
	first := j.humanSort[h.Checkpoint]
	if len(first) == 0 {
		t.Fatal("no fragment")
	}
	previous := j.humanSort
	j = newBatchPassWireJournal(nil)
	j.previousHumanSort = previous
	h.Callback.SubjectID = "<&>\xff"
	check()
	if &first[0] != &j.humanSort[h.Checkpoint][0] {
		t.Fatal("unchanged checkpoint rewritten")
	}
	h.Checkpoint = freezePassCheckpoint(bytes.Repeat([]byte{254}, 8192))
	check()
	n := math.NaN()
	h.Provenance = &NativeSourceHumanSortProvenance{Goals: []NativeSourceGoal{{SettlementValue: &n}}}
	_, got := marshalBatchPass(reflect.ValueOf(h), j)
	_, want := json.Marshal(h)
	if got == nil || want == nil || got.Error() != want.Error() {
		t.Fatal("warm sibling error", got, want)
	}
	h.Provenance = nil
	h.Checkpoint = passCheckpoint{}
	check()
	h.Checkpoint = freezePassCheckpoint([]byte{})
	check()
}

func TestHumanSortWriterGenerationBudget(t *testing.T) {
	j := newBatchPassWireJournal(nil)
	for i := 0; i < 8; i++ {
		h := &NativeSourceHumanSort{Checkpoint: freezePassCheckpoint(bytes.Repeat([]byte{byte(i)}, 200<<10))}
		got, err := marshalBatchPass(reflect.ValueOf(h), j)
		want, e := json.Marshal(h)
		if err != nil || e != nil || !bytes.Equal(bytes.Join(got, nil), want) {
			t.Fatal(i, err, e)
		}
	}
	if len(j.humanSort) == 0 || len(j.humanSort) == 8 || j.humanSortBytes > humanSortJournalBudget {
		t.Fatal("unbounded generation", len(j.humanSort), j.humanSortBytes)
	}
}
