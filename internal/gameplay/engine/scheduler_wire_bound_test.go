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
		w.Sort = &NativeSourceMatchSort{Checkpoint: blob}
		w.Matching = &NativeSourceMatchingPass{Checkpoint: blob, Move: &NativeSourceMatchedMove{BeforeCheckpoint: blob}}
		w.MatchingHistory = []*NativeSourceMatchingPass{nil, w.Matching}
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
