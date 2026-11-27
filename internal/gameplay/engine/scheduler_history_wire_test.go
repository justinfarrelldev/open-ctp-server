package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestSchedulerHistoryWireSizes(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{255}), Digest: "<&>\u2028", Move: &NativeSourceMatchedMove{Steps: []NativeSourceCallbackReference{{Actor: "x"}}, BeforeCheckpoint: freezePassCheckpoint([]byte{})}}
	w.MatchingHistory = fixtureMatchingHistory(p, nil)
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var got NativeSourceSchedulerWork
	if err = json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	changed, err := got.MatchingHistory[0].Read()
	if err != nil {
		t.Fatal(err)
	}
	changed.Move.Steps[0].Actor = "\xff<&>"
	got.MatchingHistory[0] = archiveMatchingWriter(changed)
	raw, err = json.Marshal(&got)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []int{-1, 0, 1} {
		ok, e := schedulerWorkFitsWireBound(&got, len(raw)+d)
		if e != nil || ok != (d >= 0) {
			t.Fatal(d, ok, e)
		}
	}
}
func TestSchedulerWorkIngressEscapedLimit(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	w.ExecCounts[strings.Repeat("<", maxNativeSchedulerWorkBytes/6)] = 1
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(w); err != nil {
		t.Fatal(err)
	}
	var got NativeSourceSchedulerWork
	if err := json.Unmarshal(b.Bytes(), &got); err == nil || err.Error() != "source scheduler work exceeds bound" {
		t.Fatal(err)
	}
}

func TestMeasuredPassSeparatesSignedZero(t *testing.T) {
	type row struct{ Value float64 }
	v := row{}
	var memo wireSizeMemo[row]
	for _, f := range []float64{0, math.Copysign(0, -1)} {
		v.Value = f
		got, err := memo.size("same", &v)
		raw, _ := json.Marshal(v)
		if err != nil || got != len(raw) {
			t.Fatal(f, got, err)
		}
	}
}

func TestSchedulerWireMemoStorageBounds(t *testing.T) {
	type row struct{ Text string }
	var memo wireSizeMemo[row]
	for _, width := range []int{10, maxWireMemoBytes / 2} {
		v := row{strings.Repeat("a", width)}
		for i := range maxWireMemoEntries + 1 {
			key := strconv.Itoa(i)
			if _, err := memo.size(key, &v); err != nil {
				t.Fatal(err)
			}
			if len(memo.entries) > maxWireMemoEntries || memo.bytes > maxWireMemoBytes {
				t.Fatalf("retained %d entries / %d wire bytes", len(memo.entries), memo.bytes)
			}
			if width > 10 && i >= 3 {
				break
			}
		}
	}
}

func resetWireMemoForTest[T any](memo *wireSizeMemo[T]) {
	memo.mu.Lock()
	defer memo.mu.Unlock()
	memo.entries = nil
	memo.bytes = 0
}

func TestSchedulerHistoryWirePG97(t *testing.T) {
	s := capturedBatchState(t)
	if s.Revision != 97 {
		t.Fatalf("expected rev97, got %d", s.Revision)
	}
	resetWireMemoForTest(&matchingWireSizes)
	resetWireMemoForTest(&humanWireSizes)
	resetWireMemoForTest(&remainderWireSizes)
	// Establish residency through one measured ownership boundary, not as
	// a side effect of decoding this fixture or an earlier test.
	if _, err := copyOwnedSourceTurnFields(s.NativeSourceTurn); err != nil {
		t.Fatal(err)
	}
	var rows int
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil {
			continue
		}
		rest, remaining := w.wireRemainder(maxNativeSchedulerWorkBytes)
		for _, p := range rest.MatchingHistory {
			if p != nil {
				wire, err := json.Marshal(p.borrow())
				if err != nil || p.wireSize() != len(wire) {
					t.Fatal("missing sealed matching size", err)
				}
				rows++
			}
		}
		for _, p := range rest.HumanSortHistory {
			if p != nil {
				if p.wire == nil {
					t.Fatal("missing private sort size")
				}
				rows++
			}
		}
		omitSizedReceipts(&rest, remaining)
		key := ""
		if rest.LastGoalChanges != nil {
			key = rest.LastGoalChanges.Actor
		}
		if !remainderWireSizes.candidate(key).matches((*plainSchedulerWire)(&rest)) {
			t.Fatal("missing private remainder size")
		}
		raw, e := json.Marshal(w)
		if e != nil {
			t.Fatal(e)
		}
		for _, d := range []int{-1, 0} {
			ok, e := schedulerWorkFitsWireBound(w, len(raw)+d)
			if e != nil || ok != (d == 0) {
				t.Fatal(d, ok, e)
			}
		}
	}
	if rows != 50 {
		t.Fatalf("matched %d archived receipts", rows)
	}
}

func TestSchedulerHistoryWireMalformedOrder(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	w.MatchingHistory = fixtureMatchingHistory(&NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{1}), SelectionBounds: &NativeSourcePriorityBounds{Min: 1, Max: 2}})
	good, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, from, to, want string }{
		{"base64", `"checkpoint":"AQ=="`, `"checkpoint":"BAD!"`, "illegal base64"},
		{"duplicate", `"checkpoint":"AQ=="`, `"checkpoint":"AQ==","checkpoint":false`, "unknown/duplicate native genesis field"},
		{"private metadata", `"matching_history"`, `"-":true,"matching_history"`, "unknown/duplicate native genesis field"},
		{"null", `"checkpoint":"AQ=="`, `"checkpoint":null`, "missing/null native genesis proof"},
		{"earlier nested decoder", `"max":2`, `"max":0`, "reversed source priority interval"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := bytes.Replace(good, []byte(tc.from), []byte(tc.to), 1)
			if tc.name == "earlier nested decoder" {
				raw = bytes.Replace(raw, []byte(`"checkpoint":"AQ=="`), []byte(`"checkpoint":false`), 1)
			}
			dst := *w
			err := json.Unmarshal(raw, &dst)
			if err == nil || !strings.Contains(err.Error(), tc.want) || dst.MatchingHistory[0] != w.MatchingHistory[0] {
				t.Fatal(err)
			}
		})
	}
}

func TestSchedulerHistoryWireEightMiBBoundary(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	w.Matching = &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{0xff, 0xfe}), Digest: "<&\u2028"}
	w.ExecCounts[""] = 1
	base, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	delete(w.ExecCounts, "")
	for _, delta := range []int{-1, 0, 1} {
		key := strings.Repeat("x", maxNativeSchedulerWorkBytes-len(base)+delta)
		w.ExecCounts[key] = 1
		raw, err := json.Marshal(w)
		if err != nil || len(raw) != maxNativeSchedulerWorkBytes+delta {
			t.Fatal(len(raw), err)
		}
		fits, err := schedulerWorkFitsWireBound(w, maxNativeSchedulerWorkBytes)
		if err != nil || fits != (delta <= 0) {
			t.Fatal(delta, fits, err)
		}
		var decoded NativeSourceSchedulerWork
		if err := json.Unmarshal(raw, &decoded); (err == nil) != fits {
			t.Fatal(delta, err)
		}
		delete(w.ExecCounts, key)
	}
}

func TestSchedulerHistoryWireMutationErrorBeforeBound(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	w.MatchingHistory = fixtureMatchingHistory(&NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte("a"))})
	w.HumanSort = &NativeSourceHumanSort{Provenance: &NativeSourceHumanSortProvenance{Goals: []NativeSourceGoal{{SettlementValue: new(float64)}}}}
	*w.HumanSort.Provenance.Goals[0].SettlementValue = math.Inf(1)
	if _, err := ArchiveNativeSourceHumanSort(w.HumanSort); err == nil {
		t.Fatal("retired infinite goal value")
	}
	w.HumanSortHistory = []*ArchivedHumanSort{nil}
	w.HumanSort = cloneNativeSourceHumanSort(w.HumanSort)
	*w.HumanSort.Provenance.Goals[0].SettlementValue = math.NaN()
	_, want := json.Marshal(w)
	ok, got := schedulerWorkFitsWireBound(w, 0)
	if ok || want == nil || got == nil || got.Error() != want.Error() {
		t.Fatal(ok, got, want)
	}
}

func TestSchedulerHistoryWireConstructor(t *testing.T) {
	s, err := newBoundedNativeSourceScheduler([]string{strings.Repeat("<", maxNativeSchedulerWorkBytes/12)})
	if err == nil || s != nil {
		t.Fatal("constructed oversized count maps")
	}
	s, err = newBoundedNativeSourceScheduler([]string{"<&>"})
	if err != nil {
		t.Fatal(err)
	}
	first, second := s.Slots[0].Work, s.Slots[1].Work
	first.ExecCounts["<&>"] = 7
	if second.ExecCounts["<&>"] != 0 {
		t.Fatal("shared mutable counts")
	}
}

// Empty scheduler fixture for tests that construct the other turn fields by hand.
func newNativeSourceScheduler() *NativeSourceSchedulerState {
	s, err := newBoundedNativeSourceScheduler(nil)
	if err != nil {
		panic(err)
	}
	return s
}

func TestSchedulerHistoryWireAppendAndReorder(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	pass := func(blob string) *NativeSourceMatchingPass {
		return &NativeSourceMatchingPass{Digest: "same", Checkpoint: freezePassCheckpoint([]byte(blob))}
	}
	w.MatchingHistory = fixtureMatchingHistory(pass("former"), nil)
	w.Matching = pass("current<&>")
	if err := w.admitWire(); err != nil {
		t.Fatal(err)
	}
	w.MatchingHistory = append(w.MatchingHistory, archiveMatchingWriter(w.Matching))
	w.Matching = pass("new")
	w.MatchingHistory[0], w.MatchingHistory[2] = w.MatchingHistory[2], w.MatchingHistory[0]
	w.MatchingHistory[1] = archiveMatchingWriter(pass("in place of null"))
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []int{-1, 0} {
		ok, err := schedulerWorkFitsWireBound(w, len(raw)+d)
		if err != nil || ok != (d == 0) {
			t.Fatal(d, ok, err)
		}
	}
}
