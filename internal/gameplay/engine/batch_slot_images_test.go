package engine

import (
	"bytes"
	"reflect"
	"testing"
)

func BenchmarkCapturedPrivateSlotCopy(b *testing.B) {
	s := capturedBatchState(b)
	var base BatchStateSnapshot
	if _, err := base.copyLocalState(s, &participantPublication{}); err != nil {
		b.Fatal(err)
	}
	for _, v := range []struct {
		name string
		p    *participantPublication
	}{{"cold", nil}, {"retained", &participantPublication{base: &base}}} {
		b.Run(v.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				var dst BatchStateSnapshot
				if _, err := dst.copyLocalState(s, v.p); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestBatchWorkImageReplacesEqualSizeHistoryWithoutLendingOtherFields(t *testing.T) {
	w := newNativeSourceSchedulerWork("goal")
	p := &NativeSourceMatchingPass{Digest: "a", Checkpoint: freezePassCheckpoint([]byte("test"))}
	w.MatchingHistory = fixtureMatchingHistory(p)
	out, ok, err := copyOwnedSchedulerWork(reflect.ValueOf(w))
	if err != nil || !ok {
		t.Fatal(err)
	}
	old := out.Interface().(*NativeSourceSchedulerWork)
	image := newBatchWorkImage(w, old)
	if image == nil {
		t.Fatal("no admitted image")
	}
	p.Digest = "b"
	w.MatchingHistory = fixtureMatchingHistory(p)
	next := image.successor(w)
	if next == nil || next.local == old || reflect.ValueOf(next.local.ExecCounts).Pointer() != reflect.ValueOf(old.ExecCounts).Pointer() {
		t.Fatal("recopied unrelated Work on same-sized retirement")
	}
	if next.local.MatchingHistory[0].borrow().Digest != "b" || old.MatchingHistory[0].borrow().Digest != "a" || next.local.MatchingHistory[0] == w.MatchingHistory[0] {
		t.Fatal("wrong or lent retirement")
	}
	p.Digest = "oversized replacement"
	w.MatchingHistory = fixtureMatchingHistory(p)
	if next.successor(w) != nil {
		t.Fatal("size change inherited bound")
	}
	w.MatchingHistory = matchingHistory{new(ArchivedMatchingPass)}
	if next.successor(w) != nil {
		t.Fatal("invalid handle inherited bound")
	}
}

func TestPrivateSlotCopyFallsBackOnMalformedTurn(t *testing.T) {
	w := nativeSourceCallbackCopyFixture()
	s := w.NativeSourceTurn.Scheduler
	seed := s.Slots[0]
	s.Slots = make([]NativeSourceSchedulerSlot, 32)
	for i := range s.Slots {
		s.Slots[i] = cloneNativeSourceSchedulerSlot(seed)
	}
	var base BatchStateSnapshot
	if _, err := base.copyLocalState(w, &participantPublication{}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"broken-history", "oversize-slot-array"} {
		t.Run(kind, func(t *testing.T) {
			original := s.Slots
			defer func() { s.Slots = original }()
			s.Slots = append([]NativeSourceSchedulerSlot(nil), s.Slots...)
			s.Slots[1].Work = cloneNativeSourceSchedulerWork(seed.Work)
			s.Slots[1].Work.MatchingHistory = matchingHistory{new(ArchivedMatchingPass)}
			if kind == "oversize-slot-array" {
				s.Slots = append(s.Slots, seed)
			}
			var dst BatchStateSnapshot
			_, err := dst.copyLocalState(w, &participantPublication{base: &base})
			_, want := copyAndNormalizeState(w)
			if err == nil || want == nil || reflect.TypeOf(err) != reflect.TypeOf(want) || err.Error() != want.Error() || dst.workImages != nil {
				t.Fatal("lost full-copy fallback", err, want)
			}
		})
	}
}

func TestCapturedSnapshotSharesPrivateTypedSlots(t *testing.T) {
	s := capturedBatchState(t)
	seq := new(BatchSnapshotSequence)
	a, err := seq.prepare(s, &participantPublication{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := seq.prepare(s, &participantPublication{base: a})
	if err != nil {
		t.Fatal(err)
	}
	x, y := a.state.NativeSourceTurn.Scheduler.Slots, b.state.NativeSourceTurn.Scheduler.Slots
	reused := 0
	for i := range x {
		if x[i].Work != nil && len(x[i].Goals) != 0 && reflect.ValueOf(x[i].Work.ExecCounts).Pointer() == reflect.ValueOf(y[i].Work.ExecCounts).Pointer() {
			reused++
		}
	}
	if reused == 0 {
		t.Fatal("recopied every populated private slot")
	}
	_, pub, err := a.PublicationWorld()
	if err != nil || pub == nil {
		t.Fatal(err)
	}
	frontier := pub.Frontier()
	c, err := seq.prepare(s, &participantPublication{base: frontier})
	if err != nil {
		t.Fatal(err)
	}
	reused = 0
	for i, h := range c.state.NativeSourceTurn.Scheduler.Slots {
		if len(h.Goals) > 0 && h.Work != nil && reflect.ValueOf(h.Work.ExecCounts).Pointer() == reflect.ValueOf(frontier.state.NativeSourceTurn.Scheduler.Slots[i].Work.ExecCounts).Pointer() {
			reused++
		}
	}
	if reused == 0 {
		t.Fatal("publication dropped independent typed Work records")
	}

	want, e := CanonicalStateJSON(s)
	got, err := b.CanonicalJSON()
	if e != nil || err != nil || !bytes.Equal(got, want) {
		t.Fatal("changed storage wire", e, err)
	}
	read, err := b.ReadOwned()
	cold, ce := CloneCanonicalState(s)
	if err != nil || ce != nil || !sameActorStorage(reflect.ValueOf(read), reflect.ValueOf(cold)) {
		t.Fatal("changed local mutable image", err, ce)
	}
	for i := range y {
		if y[i].Work != nil && read.NativeSourceTurn.Scheduler.Slots[i].Work == y[i].Work {
			t.Fatal("lent private slot")
		}
	}
}
