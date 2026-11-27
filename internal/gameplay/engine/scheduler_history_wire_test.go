package engine

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestSchedulerHistoryWireSizes(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	p := &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint([]byte{255}), Digest: "<&>\u2028", Move: &NativeSourceMatchedMove{Steps: []NativeSourceCallbackReference{{Actor: "x"}}, BeforeCheckpoint: freezePassCheckpoint([]byte{})}}
	w.MatchingHistory = []*NativeSourceMatchingPass{p, nil}
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var got NativeSourceSchedulerWork
	if err = json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.HistoryWire.matching) == 0 {
		t.Fatal("ingress did not measure history")
	}
	snap := got.HistoryWire.matching[0]
	if !snap.matches(got.MatchingHistory[0]) {
		t.Fatal("missing exact match")
	}
	got.MatchingHistory[0].Move.Steps[0].Actor = "\xff<&>"
	if snap.matches(got.MatchingHistory[0]) {
		t.Fatal("accepted mutated alias")
	}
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
	p := measureWire(&v, measuredWire[row]{})
	v.Value = math.Copysign(0, -1)
	if p.matches(&v) {
		t.Fatal("+0 and -0 have different JSON sizes")
	}
}

func TestSchedulerHistoryWirePG97(t *testing.T) {
	s := capturedBatchState(t)
	if s.Revision != 97 {
		t.Fatalf("expected rev97, got %d", s.Revision)
	}
	var rows, removed, beforeBytes, afterBytes, beforeCalls, afterCalls int
	for _, slot := range s.NativeSourceTurn.Scheduler.Slots {
		w := slot.Work
		if w == nil {
			continue
		}
		cold := *w
		cold.HistoryWire = schedulerHistoryWire{}
		previous, _ := cold.wireRemainder(maxNativeSchedulerWorkBytes)
		priorWire, err := json.Marshal(&previous)
		if err != nil {
			t.Fatal(err)
		}
		beforeBytes += len(priorWire)
		beforeCalls++
		remaining, _ := w.wireRemainder(maxNativeSchedulerWorkBytes)
		if !w.HistoryWire.remainder.matches(&remaining) {
			live, err := json.Marshal(&remaining)
			if err != nil {
				t.Fatal(err)
			}
			afterBytes += len(live)
			afterCalls++
		}
		rest, n := w.withoutMeasuredHistory()
		removed += n
		for i, p := range w.MatchingHistory {
			if p != nil && rest.MatchingHistory[i] == nil {
				rows++
			}
		}
		for i, p := range w.HumanSortHistory {
			if p != nil && rest.HumanSortHistory[i] == nil {
				rows++
			}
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
	t.Logf("PG97 omitted %d historical rows and accounted %d bytes (including current receipts)", rows, removed)
	t.Logf("PG97 residual marshals per slot sweep %d → %d, actual marshaled JSON bytes %d → %d (old path already stripped base64 and geometry)", beforeCalls, afterCalls, beforeBytes, afterBytes)
	if rows != 50 || removed == 0 || afterCalls != 0 {
		t.Fatal("no history removed")
	}
}

func TestSchedulerHistoryWireStableWork(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	w.measureHistoryWire()
	rest, n := w.withoutMeasuredHistory()
	if !w.HistoryWire.remainder.matches(&rest) || n != 0 {
		t.Fatal("unchanged work remainder still needs encoding")
	}
	w.ExecCounts["<&"] = 7
	rest, _ = w.withoutMeasuredHistory()
	if w.HistoryWire.remainder.matches(&rest) {
		t.Fatal("admitted changed map")
	}
}

func TestSchedulerHistoryWireMalformedOrder(t *testing.T) {
	w := newNativeSourceSchedulerWork()
	w.MatchingHistory = []*NativeSourceMatchingPass{{Checkpoint: freezePassCheckpoint([]byte{1}), SelectionBounds: &NativeSourcePriorityBounds{Min: 1, Max: 2}}}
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
	w.measureHistoryWire()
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
	w.MatchingHistory = []*NativeSourceMatchingPass{{Checkpoint: freezePassCheckpoint([]byte("a"))}}
	w.measureHistoryWire()
	w.HumanSort = &NativeSourceHumanSort{Provenance: &NativeSourceHumanSortProvenance{Goals: []NativeSourceGoal{{SettlementValue: new(float64)}}}}
	*w.HumanSort.Provenance.Goals[0].SettlementValue = math.Inf(1)
	w.HumanSortHistory = []*NativeSourceHumanSort{w.HumanSort}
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
	if first.HistoryWire.remainder.owned == nil {
		t.Fatal("missing constructor size")
	}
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
	w.MatchingHistory = []*NativeSourceMatchingPass{pass("former"), nil}
	w.Matching = pass("current<&>")
	w.measureHistoryWire()
	current := w.HistoryWire.currentMatching
	w.MatchingHistory = append(w.MatchingHistory, w.Matching)
	w.Matching = pass("new")
	w.measureHistoryWire()
	if w.HistoryWire.matching[2] != current {
		t.Fatal("remeasured an unchanged current pass on append")
	}
	w.MatchingHistory[0], w.MatchingHistory[2] = w.MatchingHistory[2], w.MatchingHistory[0]
	w.MatchingHistory[1] = pass("in place of null")
	projected, _ := w.withoutMeasuredHistory()
	for i, old := range w.MatchingHistory {
		if projected.MatchingHistory[i] != old {
			t.Fatal("admitted a displaced history entry", i)
		}
	}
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
