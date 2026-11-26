package engine

import (
	"context"
	"math"
	"reflect"
	"testing"
)

func TestSchedulerMatchingRunMatchesSeparateTrials(t *testing.T) {
	for _, mode := range []string{"positive", "entry-exhausted", "matching-exhausted", "borrowed"} {
		t.Run(mode, func(t *testing.T) {
			s := beginSchedulerCapture(t)
			if mode == "borrowed" {
				s.ctx = context.WithValue(context.Background(), struct{}{}, true)
			}
			// Primary enters POST, POST consumes, then entry and squad changes each advance once.
			switch mode {
			case "entry-exhausted":
				s.state.NativeSourceTurn.Generation = math.MaxUint64 - 2
			case "matching-exhausted":
				s.state.NativeSourceTurn.Generation = math.MaxUint64 - 3
			}
			s.state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = s.state.NativeSourceTurn.Generation
			ref := *s
			root := *s.state
			ref.state = &root
			var want *nativeMatchingDispatch
			err := ref.runBeginSchedulerCallbacks(callbackNeedsAdmission)
			if err != nil {
				t.Fatal("expected scheduler release", err)
			}
			if mode != "borrowed" {
				err = beginNativeSourceEvent(ref.state, &ref)
				if err == nil {
					want, err = ref.runMatchingPrefix()
				}
			}
			got, actual := s.runSchedulerMatchingPrefix(callbackNeedsAdmission, s.ctx == context.Background())
			if (err == nil) != (actual == nil) || err != nil && err.Error() != actual.Error() || !reflect.DeepEqual(want, got) || !reflect.DeepEqual(root, *s.state) || ref.clearOnlyPrepared != s.clearOnlyPrepared {
				t.Fatal("scheduler/matching boundary differs", err, actual, want, got)
			}
			if mode == "positive" && (got == nil || !got.positive) || (mode == "entry-exhausted" || mode == "matching-exhausted") && actual == nil {
				t.Fatal("did not reach expected boundary")
			}
		})
	}
}

func BenchmarkSchedulerMatchingPrefix(b *testing.B) {
	base := beginSchedulerCapture(b)
	for _, joined := range []bool{false, true} {
		name := "separate"
		if joined {
			name = "joined"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				s := *base
				root := *base.state
				s.state = &root
				var d *nativeMatchingDispatch
				var err error
				if joined {
					d, err = s.runSchedulerMatchingPrefix(callbackNeedsAdmission, true)
				} else {
					if err = s.runBeginSchedulerCallbacks(callbackNeedsAdmission); err == nil {
						err = beginNativeSourceEvent(s.state, &s)
					}
					if err == nil {
						d, err = s.runMatchingPrefix()
					}
				}
				if err != nil || d == nil || !d.positive {
					b.Fatal(err, d)
				}
			}
		})
	}
}
