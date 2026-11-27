package engine

import (
	"bytes"
	"os"
	"reflect"
	"testing"
	"time"
)

// Exercise the actual publication boundary, not just row-level error returns.
func TestBatchSequenceLateFailureKeepsHumanSortFragment(t *testing.T) {
	h := &NativeSourceHumanSort{Checkpoint: freezePassCheckpoint(bytes.Repeat([]byte{1}, 8192))}
	j := newBatchPassWireJournal(nil)
	if _, err := marshalBatchPass(reflect.ValueOf(h), j); err != nil {
		t.Fatal(err)
	}
	seq := BatchSnapshotSequence{humanSort: j.humanSort}
	original := seq.humanSort[h.Checkpoint]
	if len(original) == 0 {
		t.Fatal("checkpoint not journaled")
	}
	bad := richState()
	bad.Audit.UpdatedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	if snap, err := seq.Prepare(bad); snap != nil || err == nil {
		t.Fatal("accepted unencodable audit timestamp")
	}
	retained := seq.humanSort[h.Checkpoint]
	if len(retained) == 0 || &original[0] != &retained[0] {
		t.Fatal("late failure replaced previous checkpoint fragment")
	}
}

func TestCapturedBatchSequenceFailedHumanSortReplacement(t *testing.T) {
	path := os.Getenv("CTP_PREVIOUS_HUMAN_SORT_CAPTURE")
	if path == "" {
		t.Skip("requires earlier checkpoint frontier and CTP_VALIDATION_CAPTURE")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a, err := DecodeCanonicalStateJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	b := capturedBatchState(t)
	var seq, control BatchSnapshotSequence
	if _, err := seq.Prepare(a); err != nil {
		t.Fatal(err)
	}
	if _, err := control.Prepare(b); err != nil {
		t.Fatal(err)
	}
	var changed passCheckpoint
	for key := range control.humanSort {
		if _, ok := seq.humanSort[key]; !ok {
			changed = key
			break
		}
	}
	if !changed.present || len(seq.humanSort) == 0 {
		t.Fatal("expected a new HumanSort checkpoint on the later frontier")
	}
	before := seq.humanSort
	b.Audit.UpdatedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	if snap, err := seq.Prepare(b); err == nil || snap != nil {
		t.Fatal("accepted late codec error")
	}
	if _, ok := seq.humanSort[changed]; ok {
		t.Fatal("published new checkpoint from failed prepare")
	}
	for k, v := range before {
		got := seq.humanSort[k]
		if len(got) == 0 || &v[0] != &got[0] {
			t.Fatal("lost prior checkpoint field on failed generation")
		}
	}
}
