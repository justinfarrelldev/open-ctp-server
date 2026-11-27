package engine

import (
	"bytes"
	"encoding/json"
	"testing"
)

func BenchmarkSchedulerCheckpointWireBound(b *testing.B) {
	s := capturedBatchState(b)
	slots := s.NativeSourceTurn.Scheduler.Slots
	for _, bounded := range []bool{false, true} {
		name := "marshal"
		if bounded {
			name = "separated"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				for _, slot := range slots {
					if slot.Work == nil {
						continue
					}
					if bounded {
						ok, err := schedulerWorkFitsWireBound(slot.Work, maxNativeSchedulerWorkBytes)
						if !ok || err != nil {
							b.Fatal(err)
						}
					} else {
						raw, err := json.Marshal(slot.Work)
						if err != nil || len(raw) > maxNativeSchedulerWorkBytes {
							b.Fatal(err)
						}
					}
				}
			}
		})
	}
}

func TestSchedulerCheckpointWireBound(t *testing.T) {
	for n := 0; n < 8; n++ {
		blob := bytes.Repeat([]byte{255}, n)
		w := newNativeSourceSchedulerWork()
		w.Sort = &NativeSourceMatchSort{Checkpoint: freezeSortCheckpoint(blob)}
		w.Matching = &NativeSourceMatchingPass{Checkpoint: freezePassCheckpoint(blob), Move: &NativeSourceMatchedMove{BeforeCheckpoint: freezePassCheckpoint(blob)}}
		w.MatchingHistory = fixtureMatchingHistory(nil, w.Matching)
		w.Coastal = &NativeSourceCoastalMission{Checkpoint: blob}
		w.HumanSort = &NativeSourceHumanSort{Checkpoint: freezePassCheckpoint(blob)}
		w.HumanSortHistory = []*ArchivedHumanSort{mustArchiveSort(t, w.HumanSort), nil}
		w.Matching.NoActionTail = &NativeSourceMatchingNoActionTail{BeforeCheckpoint: blob, PhysicalCheckpoint: blob}
		w.Matching.Paired = &NativeSourcePairedMatch{FirstCheckpoint: blob}
		w.Matching.ClearOnly = &NativeSourceMatchedClear{BeforeCheckpoint: blob}
		bytesTaken := 0
		rest := withoutLiveWorkCheckpoints(w, func(p []byte) { bytesTaken += len(p) }, func(p passCheckpoint) { bytesTaken += len(p.raw) })
		if bytesTaken != 9*n || rest.MatchingHistory[1] != w.MatchingHistory[1] {
			t.Fatalf("separated %d live bytes, want %d, and no retired pass walk", bytesTaken, 9*n)
		}
		if n != 0 && (len(rest.HumanSort.Checkpoint.raw) != 0 || len(w.Matching.NoActionTail.BeforeCheckpoint) != n) {
			t.Fatal("did not isolate checkpoint paths")
		}
		raw, e := json.Marshal(w)
		if e != nil {
			t.Fatal(e)
		}
		for _, delta := range []int{-1, 0, 1} {
			ok, e := schedulerWorkFitsWireBound(w, len(raw)+delta)
			if e != nil || ok != (delta >= 0) {
				t.Fatal(n, delta, ok, e)
			}
		}
	}
}
