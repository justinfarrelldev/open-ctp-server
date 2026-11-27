package engine

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestSchedulerWireFactoryIdleSlotIdentity(t *testing.T) {
	live, _ := nativeSourceSettleTargetsFixture(t)
	raw, err := json.Marshal(live)
	if err != nil {
		t.Fatal(err)
	}
	cache := newDecodedStateCache(1, len(raw))
	cold, err := cache.decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	shared := errors.New("shared idle evidence")
	separate := errors.New("separate slots")
	sources := Sources{PrepareNativePolicyResult: func(s State, _ NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		slots := s.NativeSourceTurn.Scheduler.Slots
		// Neither idle work graph should share a nonempty map or pointer.
		seen := make(map[uintptr]bool)
		var alias bool
		for i, slot := range slots[2:4] {
			visitWorkStorage(reflect.ValueOf(slot.Work), func(v reflect.Value) {
				if v.Kind() == reflect.Map || v.Kind() == reflect.Pointer {
					if i == 0 {
						seen[v.Pointer()] = true
					} else if seen[v.Pointer()] {
						alias = true
					}
				}
			})
		}
		if alias {
			return nil, shared
		}
		return nil, separate
	}}
	for _, s := range []State{live, cold} {
		_, err := requestNativeParticipantBody(s, NativeParticipantCursor{}, nil, nil, sources, nativeParticipantExecute)
		if err != separate {
			t.Errorf("factory observed %v", err)
		}
	}
}

// Walk even unexported children without using Interface or unsafe.
func visitWorkStorage(v reflect.Value, visit func(reflect.Value)) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			visit(v)
			visitWorkStorage(v.Elem(), visit)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			visitWorkStorage(v.Field(i), visit)
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			visitWorkStorage(v.Index(i), visit)
		}
	case reflect.Map:
		if !v.IsNil() {
			visit(v)
		}
	}
}

func TestSchedulerWireReturnedCopyReflectionIsolation(t *testing.T) {
	live, _ := nativeSourceSettleTargetsFixture(t)
	raw, err := json.Marshal(live)
	if err != nil {
		t.Fatal(err)
	}
	cache := newDecodedStateCache(1, len(raw))
	readWork := func() *NativeSourceSchedulerWork {
		s, err := cache.decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		return s.NativeSourceTurn.Scheduler.Slots[2].Work
	}
	returned := readWork()
	done := make(chan struct{})
	stop := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				visitWorkStorage(reflect.ValueOf(returned), func(v reflect.Value) {
					if v.Kind() == reflect.Map {
						v.Clear()
					}
				})
			}
		}
	}()
	defer func() { close(stop); <-done }()
	for range 3 {
		if w := readWork(); len(w.ExecCounts) != 1 || len(w.PrunedCounts) != 1 {
			t.Fatal("returned maps reached the retained decode graph")
		}
	}
	retained := cache.entries[string(raw)].NativeSourceTurn.Scheduler.Slots[2].Work
	if h := reflect.ValueOf(retained).Elem().FieldByName("HistoryWire"); h.IsValid() {
		t.Fatal("private wire evidence reachable through retained graph")
	}
}

func BenchmarkPG97SchedulerWireOwnedCopy(b *testing.B) {
	s := capturedBatchState(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := cloneOwnedState(s); err != nil {
			b.Fatal(err)
		}
	}
}
