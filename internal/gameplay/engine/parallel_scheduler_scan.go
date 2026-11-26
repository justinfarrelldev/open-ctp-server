package engine

import (
	"runtime"
	"sync"
)

// Leave the requesting goroutine busy and bound extra workers across ALL
// games; never wait for a worker held by another (possibly nested) scan.
var schedulerScanWorkers = make(chan struct{}, 3)

func schedulerScanLanes(slots []NativeSourceSchedulerSlot) int {
	active := 0
	for _, s := range slots {
		if len(s.Goals)+len(s.NewGoals) >= 32 || s.Work != nil && len(s.Work.MatchingHistory) >= 2 {
			active++
		}
	}
	maxLanes := min(active, runtime.GOMAXPROCS(0), cap(schedulerScanWorkers)+1)
	n := 1
	for n < maxLanes {
		select {
		case schedulerScanWorkers <- struct{}{}:
			n++
		default:
			return n
		}
	}
	return n
}
func releaseSchedulerScanLanes(n int) {
	for ; n > 1; n-- {
		<-schedulerScanWorkers
	}
}

// Source diagnostics are ordered by slot, independent of when a worker
// finishes. Also deliver a programmer panic on the requesting goroutine, and
// only if serial inspection would have reached that slot. Join all readers
// before returning or publishing any subsequent world mutation.
func scanSchedulerLanes(lanes, count int, prepare func() func(int) error) error {
	if lanes == 1 {
		scan := prepare()
		for i := 0; i < count; i++ {
			if err := scan(i); err != nil {
				return err
			}
		}
		return nil
	}
	type failure struct {
		index    int
		err      error
		panicked any
	}
	results := make([]failure, lanes)
	var wg sync.WaitGroup
	run := func(lane int) {
		i := lane
		defer func() {
			if v := recover(); v != nil {
				results[lane] = failure{index: i, panicked: v}
			}
		}()
		scan := prepare()
		for ; i < count; i += lanes {
			if err := scan(i); err != nil {
				results[lane] = failure{index: i, err: err}
				return
			}
		}
	}
	for lane := 1; lane < lanes; lane++ {
		wg.Add(1)
		go func(lane int) { defer wg.Done(); run(lane) }(lane)
	}
	run(0)
	wg.Wait()
	first := failure{index: count}
	for _, f := range results {
		if (f.err != nil || f.panicked != nil) && f.index < first.index {
			first = f
		}
	}
	if first.panicked != nil {
		panic(first.panicked)
	}
	return first.err
}
