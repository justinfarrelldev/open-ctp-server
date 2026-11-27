package engine

import (
	"bytes"
	"encoding"
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestBatchMatchingWireReuse(t *testing.T) {
	p := &NativeSourceMatchingPass{Digest: "same", Checkpoint: freezePassCheckpoint([]byte("original")), Move: &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint([]byte{}), Steps: []NativeSourceCallbackReference{{SubjectID: "<&>"}}}}
	j := newBatchPassWireJournal(nil)
	a, err := j.encode(p)
	if err != nil {
		t.Fatal(err)
	}
	j = newBatchPassWireJournal(j.next)
	b, err := j.encode(p)
	if err != nil || &a[0] != &b[0] {
		t.Fatal("unchanged row re-encoded", err)
	}
	for _, change := range []func(){
		func() { p.Move.Steps[0].SubjectID = "other" },
		func() { p.Move.BeforeCheckpoint = passCheckpoint{} },
		func() { p.Checkpoint = freezePassCheckpoint([]byte("different")) },
		func() { p.Move = nil },
		func() { p.Batch = &NativeSourceMoveBatch{First: []byte("mutable")} },
		func() { p.Batch.First[2]++ },
	} {
		change()
		j = newBatchPassWireJournal(j.next)
		c, err := j.encode(p)
		want, _ := json.Marshal(p)
		if err != nil || &b[0] == &c[0] || !bytes.Equal(c, want) {
			t.Fatal("stale wire", err)
		}
		b = c
	}
}

func TestBatchPassWireCheckpointContract(t *testing.T) {
	for _, tc := range []struct {
		typ        reflect.Type
		field, tag string
	}{
		{reflect.TypeFor[NativeSourceMatchingPass](), "Checkpoint", "checkpoint"},
		{reflect.TypeFor[NativeSourceMatchedMove](), "BeforeCheckpoint", "before_checkpoint"},
		{reflect.TypeFor[NativeSourceHumanSort](), "Checkpoint", "checkpoint"},
	} {
		for _, codec := range []reflect.Type{reflect.TypeFor[json.Marshaler](), reflect.TypeFor[encoding.TextMarshaler]()} {
			if reflect.PointerTo(tc.typ).Implements(codec) {
				t.Fatalf("%s has custom encoding", tc.typ)
			}
		}
		f, ok := tc.typ.FieldByName(tc.field)
		if !ok || f.Type != reflect.TypeFor[passCheckpoint]() || f.Tag.Get("json") != tc.tag {
			t.Fatalf("changed checkpoint encoding on %s", tc.typ)
		}
	}
}

func TestBatchMatchingWireIntermediateError(t *testing.T) {
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("record"))}
	slot := NativeSourceSchedulerSlot{Work: &NativeSourceSchedulerWork{Matching: p}}
	first := newBatchPassWireJournal(nil)
	if _, err := batchSlotWire(&slot, first); err != nil {
		t.Fatal(err)
	}
	// A cached record moved from current to history. A later, fallible field
	// must still be visited before the snapshot can be accepted or discarded.
	slot.Work.Matching = nil
	slot.Work.MatchingHistory = []*NativeSourceMatchingPass{nil, p}
	n := math.NaN()
	slot.Goals = []NativeSourceGoal{{SettlementValue: &n}}
	next := newBatchPassWireJournal(first.next)
	_, got := batchSlotWire(&slot, next)
	_, want := json.Marshal(&slot)
	if want == nil || got == nil || got.Error() != want.Error() {
		t.Fatal(got, want)
	}
	if &next.next[p.Digest].wire[0] != &first.next[p.Digest].wire[0] {
		t.Fatal("did not exercise a warm row")
	}
}

func TestBatchSnapshotSequenceRejectsIntermediate(t *testing.T) {
	var seq BatchSnapshotSequence
	s := richState()
	if _, err := seq.Prepare(s); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*State){
		func(v *State) { v.SchemaVersion = -1 },
		func(v *State) { v.Audit.UpdatedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) },
	} {
		bad := s
		mutate(&bad)
		snap, err := seq.Prepare(bad)
		_, want := CanonicalStateJSON(bad)
		if snap != nil || err == nil || want == nil || err.Error() != want.Error() {
			t.Fatal(snap, err, want)
		}
	}
}

func TestCapturedMatchingWireSequence(t *testing.T) {
	s := capturedBatchState(t)
	var seq BatchSnapshotSequence
	var rulesField *batchRulesWire
	for i := 0; i < 2; i++ {
		snap, err := seq.Prepare(s)
		if err != nil {
			t.Fatal(err)
		}
		if seq.rules == nil || (i > 0 && seq.rules != rulesField) {
			t.Fatal("unchanged canonical rules field not retained across frontiers")
		}
		rulesField = seq.rules
		if len(seq.matching) == 0 {
			t.Fatal("capture contains no matching records")
		}
		read, err := snap.ReadOwned()
		if err != nil {
			t.Fatal(err)
		}
		for _, slot := range read.NativeSourceTurn.Scheduler.Slots {
			if slot.Work != nil && slot.Work.Matching != nil {
				slot.Work.Matching.Digest = "reader edit"
			}
		}
		got, err := snap.CanonicalJSON()
		if err != nil {
			t.Fatal(err)
		}
		want, err := CanonicalStateJSON(s)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("frontier %d: canonical mismatch: %v", i, err)
		}
		s.Audit.UpdatedAt = time.Unix(1, 0).UTC()
	}
}
