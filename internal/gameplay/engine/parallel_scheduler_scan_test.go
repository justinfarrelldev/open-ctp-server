package engine

import (
	"errors"
	"testing"
	"time"
)

func TestParallelSchedulerSlotsReturnFirstFailure(t *testing.T) {
	first := errors.New("earlier source slot")
	second := errors.New("later source slot")
	started := make(chan struct{})
	later := make(chan struct{})
	err := scanSchedulerLanes(2, 6, func() func(int) error {
		return func(i int) error {
			switch i {
			case 0:
				close(started)
				select {
				case <-later:
				case <-time.After(2 * time.Second):
					return errors.New("did not overlap independent slots")
				}
			case 1:
				<-started
				close(later)
			case 2:
				return first
			case 3:
				return second
			}
			return nil
		}
	})
	if err != first {
		t.Fatal(err)
	}
}

func TestParallelSchedulerSlotsDoNotReportUnreachedPanic(t *testing.T) {
	want := errors.New("first bad slot")
	run := func(first int) error {
		return scanSchedulerLanes(2, 8, func() func(int) error {
			return func(i int) error {
				if i == first {
					return want
				}
				if i == 3 {
					panic("bad slot three")
				}
				return nil
			}
		})
	}
	if err := run(2); err != want {
		t.Fatalf("first error %v", err)
	}
	defer func() {
		if got := recover(); got != "bad slot three" {
			t.Fatalf("panic changed: %v", got)
		}
	}()
	_ = run(4)
}

func TestHugeSchedulerParallelErrorsMatchSerial(t *testing.T) {
	s := capturedBatchState(t)
	r, err := runtimeRulesForState(s)
	if err != nil {
		t.Fatal(err)
	}
	slots := s.NativeSourceTurn.Scheduler.Slots
	check := func() {
		t.Helper()
		n := schedulerScanLanes(slots)
		releaseSchedulerScanLanes(n)
		if n < 2 {
			t.Skip("requires parallelism and several established actors")
		}
		program, err := r.NativeController.Program()
		if err != nil {
			t.Fatal(err)
		}
		definitions := program.RecordIDs("Goal")
		catalog := newSchedulerCatalogScan(program)
		prep := nativeExploreStaticPreparation{runtime: r, rulesHash: s.Rules.ContentHash, scanProgram: program}
		var want error
		for i, slot := range slots {
			want = validateSchedulerSlotWork(s, i, slot, r, definitions, &catalog, &prep, nil)
			if want != nil {
				break
			}
		}
		got := validateNativeSourceSchedulerWork(s, r)
		if (want == nil) != (got == nil) || want != nil && want.Error() != got.Error() {
			t.Fatalf("parallel %v, serial %v", got, want)
		}
	}
	check()
	first := -1
	for i := range slots {
		if w := slots[i].Work; w != nil {
			if first < 0 {
				first = i
				w.TotalAgents++
			} else {
				w.Squads = nil
				break
			}
		}
	}
	check()
}

func BenchmarkHugeSchedulerSlotScan(b *testing.B) {
	s := capturedBatchState(b)
	r, err := runtimeRulesForState(s)
	if err != nil {
		b.Fatal(err)
	}
	if err = validateNativeSourceSchedulerWork(s, r); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err = validateNativeSourceSchedulerWork(s, r); err != nil {
			b.Fatal(err)
		}
	}
}
