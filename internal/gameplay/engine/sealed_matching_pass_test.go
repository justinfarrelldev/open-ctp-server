package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func editMatchingFixture(t *testing.T, handle *ArchivedMatchingPass, edit func(*NativeSourceMatchingPass)) func() {
	t.Helper()
	previous := *handle
	p, err := handle.Read()
	if err != nil {
		t.Fatal(err)
	}
	edit(p)
	*handle = *archiveMatchingRaw(p)
	return func() { *handle = previous }
}

func fixtureMatchingHistory(rows ...*NativeSourceMatchingPass) matchingHistory {
	h := make(matchingHistory, len(rows))
	for i, row := range rows {
		if row != nil {
			h[i] = archiveMatchingRaw(copyMatchingStorage(row))
		}
	}
	return h
}

func TestMatchingHistoryClonesHandlesNotFormerWorldEvidence(t *testing.T) {
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("kernel")), Digest: "first"}
	w := newNativeSourceSchedulerWork()
	w.MatchingHistory = matchingHistory{archiveMatchingWriter(p)}
	before := w.MatchingHistory[0]
	next := cloneNativeSourceSchedulerWork(w)
	if next.MatchingHistory[0] == before || next.MatchingHistory[0].record != before.record {
		t.Fatal("writer deep-copied a fixed record or lent the handle")
	}
	var raw, _ = json.Marshal(p)
	if err := json.Unmarshal(raw, next.MatchingHistory[0]); err != nil {
		t.Fatal(err)
	}
	if w.MatchingHistory[0].record != before.record || w.MatchingHistory[0].record == next.MatchingHistory[0].record {
		t.Fatal("replaced writer corrupted sibling history")
	}
}

func TestRestoredMatchingWriterReturnsToExactCodecStorage(t *testing.T) {
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("cp")), Move: &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint([]byte("a")), Steps: make([]NativeSourceCallbackReference, 3)}}
	wire, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var a ArchivedMatchingPass
	if err = json.Unmarshal(wire, &a); err != nil {
		t.Fatal(err)
	}
	w := newNativeSourceSchedulerWork()
	w.MatchingHistory = matchingHistory{&a}
	writer := cloneNativeSourceSchedulerWork(w)
	v, used, err := copyOwnedWorkLeaf(reflect.ValueOf(writer.MatchingHistory))
	if err != nil || !used {
		t.Fatalf("codec redecoded retired row: %v %v", used, err)
	}
	got := v.Interface().(matchingHistory)[0]
	if got == &a || got.record != a.record {
		t.Fatal("codec did not transfer detached handle to exact restored storage")
	}
}

func TestSealedMatchingPassOwnsWriterAndWireSize(t *testing.T) {
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("kernel")), Digest: "<one>", Move: &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint([]byte("before")), Steps: []NativeSourceCallbackReference{{Actor: "old"}}}}
	want, err := json.Marshal(cloneNativeSourceMatchingPass(p))
	if err != nil {
		t.Fatal(err)
	}
	a := archiveMatchingWriter(p)
	p.Move.Steps[0].Actor = "source mutation"
	got, err := json.Marshal(a)
	if err != nil || !bytes.Equal(want, got) || a.wireSize() != len(want) {
		t.Fatalf("retired writer lost exact wire: %d %d %v", len(got), len(want), err)
	}
	read, err := a.Read()
	if err != nil {
		t.Fatal(err)
	}
	read.Move.Steps[0].Actor = "reader mutation"
	if a.borrow().Move.Steps[0].Actor != "old" {
		t.Fatal("mutable read escaped into archive")
	}
	var restored ArchivedMatchingPass
	if err = json.Unmarshal(got, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.record == a.record || restored.wireSize() != len(want) {
		t.Fatal("restored record did not mint fresh storage")
	}
	reader := restored
	replacement := *p
	replacement.Digest = "next"
	raw, err := json.Marshal(replacement)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &reader); err != nil {
		t.Fatal(err)
	}
	if restored.borrow().Digest != "<one>" {
		t.Fatal("replacement corrupted original record")
	}
}
