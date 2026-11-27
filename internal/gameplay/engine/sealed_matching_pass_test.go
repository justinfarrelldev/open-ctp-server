package engine

import (
	"bytes"
	"encoding/json"
	"math"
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

// Before sealing, MatchingHistory held []*NativeSourceMatchingPass; its
// elements were fields-only in the typed Work copier, unlike cold JSON.
func TestMatchingArchiveWorkCopyStorage(t *testing.T) {
	for _, digest := range []string{"plain", "\xff"} {
		t.Run(digest, func(t *testing.T) {
			p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("a"))}
			mid := *p
			mid.Digest = digest
			mid.Move = &NativeSourceMatchedMove{BeforeCheckpoint: p.Checkpoint, Steps: make([]NativeSourceCallbackReference, 3)}
			rows := []*NativeSourceMatchingPass{p, &mid, p}
			ref, err := ownedSchedulerWorkCopier.CopyReflect(reflect.ValueOf(rows))
			if err != nil {
				t.Fatal(err)
			}
			want := ref.Interface().([]*NativeSourceMatchingPass)
			w := newNativeSourceSchedulerWork()
			w.MatchingHistory = fixtureMatchingHistory(rows...)
			got, used, err := copyOwnedSchedulerWork(reflect.ValueOf(w))
			if err != nil || !used {
				t.Fatalf("typed work %v %v", used, err)
			}
			history := got.Interface().(*NativeSourceSchedulerWork).MatchingHistory
			if cap(history) != cap(want) || cap(want) != 3 {
				t.Fatalf("typed cap=%d old=%d", cap(history), cap(want))
			}
			for i, h := range history {
				if !sameActorStorage(reflect.ValueOf(h.borrow()), reflect.ValueOf(want[i])) {
					t.Fatalf("row %d storage differs", i)
				}
				if i != 1 && (h == w.MatchingHistory[i] || h.record != w.MatchingHistory[i].record) {
					t.Fatal("fixed sibling not shared behind detached handle")
				}
			}
			raw, err := json.Marshal(w)
			if err != nil {
				t.Fatal(err)
			}
			var cold NativeSourceSchedulerWork
			if err = json.Unmarshal(raw, &cold); err != nil {
				t.Fatal(err)
			}
			raw, err = json.Marshal(rows)
			if err != nil {
				t.Fatal(err)
			}
			var oldCold []*NativeSourceMatchingPass
			if err = json.Unmarshal(raw, &oldCold); err != nil {
				t.Fatal(err)
			}
			if cap(cold.MatchingHistory) != cap(oldCold) || cap(oldCold) == cap(want) {
				t.Fatalf("cold cap=%d old=%d", cap(cold.MatchingHistory), cap(oldCold))
			}
			for i, h := range cold.MatchingHistory {
				if !sameActorStorage(reflect.ValueOf(h.borrow()), reflect.ValueOf(oldCold[i])) {
					t.Fatal("cold row storage", i)
				}
			}
		})
	}
}
func TestMatchingArchiveWorkCopyErrorOrder(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("a")), Move: &NativeSourceMatchedMove{}}
	nan := &NativeSourceMatchingPass{Checkpoint: p.Checkpoint, RuinFollowup: &NativeSourceRuinFollowup{}}
	nan.RuinFollowup.Strength.Strength.Attack = math.NaN()
	for _, rows := range [][]*NativeSourceMatchingPass{{p}, {p, nan}} {
		w.MatchingHistory = fixtureMatchingHistory(rows...)
		_, used, err := copyOwnedSchedulerWork(reflect.ValueOf(w))
		if !used {
			t.Fatal("unexpected decline")
		}
		raw, want := json.Marshal(rows)
		if want == nil {
			var cold []*NativeSourceMatchingPass
			want = json.Unmarshal(raw, &cold)
		}
		if want == nil {
			t.Fatal("invalid fixture")
		}
		checkMatchingArchiveError(t, err, want)
	}
}

func assertMatchingFixtureWire(t *testing.T, history matchingHistory) {
	t.Helper()
	for i, h := range history {
		raw, err := json.Marshal(h)
		if err != nil {
			t.Fatal(err)
		}
		row, err := json.Marshal(h.borrow())
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(raw, row) {
			t.Fatalf("matching handle %d serialized stale evidence", i)
		}
	}
}
