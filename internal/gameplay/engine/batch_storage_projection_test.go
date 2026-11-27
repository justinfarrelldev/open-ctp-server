package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func BenchmarkCapturedSchedulerStorageProjection(b *testing.B) {
	s := capturedBatchState(b)
	for _, c := range []struct {
		name string
		copy func(State) (State, error)
	}{{"owned", normalizedStorageCopy}, {"encoder", batchStorageCopy}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				if _, e := c.copy(s); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}

func TestBatchStorageProjectsSchedulerWithoutCopyingReadOnlyRows(t *testing.T) {
	s := nativeSourceCallbackCopyFixture()
	slot := &s.NativeSourceTurn.Scheduler.Slots[0]
	e := &NativeSourceGoalEvaluation{Explore: &NativeSourceExploreDecision{}}
	e.Explore.Strategy.Overlays = []string{"policy"}
	slot.Goals[0].Evaluation = e
	slot.Work.ExecCounts["goal"] = 1
	empty := slot.Goals[0]
	empty.Evaluation = cloneNativeSourceGoalEvaluation(e)
	empty.Evaluation.Explore.Strategy.Overlays = nil
	slot.Goals = append(slot.Goals, empty)
	got, err := batchStorageCopy(s)
	ref, we := normalizedStorageCopy(s)
	if err != nil || we != nil {
		t.Fatal(err, we)
	}
	g := got.NativeSourceTurn.Scheduler.Slots[0]
	if g.Goals[0].Evaluation != e || reflect.ValueOf(g.Work.ExecCounts).Pointer() != reflect.ValueOf(slot.Work.ExecCounts).Pointer() {
		t.Fatal("cloned local encoder-only inputs")
	}
	if g.Goals[1].Evaluation.Explore.Strategy.Overlays == nil || slot.Goals[1].Evaluation.Explore.Strategy.Overlays != nil {
		t.Fatal("lost manual nil-to-empty projection")
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(ref)
	if !bytes.Equal(a, b) {
		t.Fatal("changed projected wire")
	}
	local, err := copyAndNormalizeState(got)
	cold, ce := copyAndNormalizeState(ref)
	if err != nil || ce != nil || !sameActorStorage(reflect.ValueOf(local), reflect.ValueOf(cold)) {
		t.Fatal("not storage-clone equivalent", err, ce)
	}
}
