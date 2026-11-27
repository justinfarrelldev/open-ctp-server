package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestSchedulerProducerAdmissionSelectsOwnedWritesAndLiveWork(t *testing.T) {
	s := unrankedMatchingFixture(t)
	p := &schedulerProducerFrontier{trial: s, selected: 1}
	if err := p.validateTurn(*s.state, s.runtime); err != nil {
		t.Fatal(err)
	}
	old := s.state.NativeSourceTurn
	if slots, ok := p.dirtySlots(*s.state, s.runtime); !ok || slots != 0 {
		t.Fatalf("unchanged scoped source = %#x (%v)", slots, ok)
	}
	p.beginSelectedWorkWrite()
	next := *s.state
	next.NativeSourceTurn = cloneNativeSourceTurn(old)
	next.NativeSourceTurn.Generation++
	next.NativeSourceTurn.Scheduler.Slots[31].Work = &NativeSourceSchedulerWork{}
	next.NativeSourceTurn.Events.NextSerial++ // independently invalid event count
	want := validateNativeSourceTurn(next, s.runtime)
	if slots, ok := p.dirtySlots(next, s.runtime); !ok || slots != 1<<31|1<<1 {
		t.Fatalf("exact foreign writer delta plus selected slot = %#x (%v)", slots, ok)
	}
	if got := p.validateTurn(next, s.runtime); want == nil || got == nil || got.Error() != want.Error() {
		t.Fatalf("changed foreign Work did not retain first error: scoped %v, cold %v", got, want)
	}
	if s.state.NativeSourceTurn != old {
		t.Fatal("failed candidate replaced original")
	}
}

func TestSchedulerProducerAdmissionDropsUnexpectedFIFOWrite(t *testing.T) {
	s := unrankedMatchingFixture(t)
	if newSchedulerProducerFrontier(context.Background(), s) != nil {
		t.Fatal("standalone ProcessMatches is not a held BeginScheduler producer")
	}
	p := &schedulerProducerFrontier{trial: s, selected: 1}
	if err := p.validateTurn(*s.state, s.runtime); err != nil {
		t.Fatal(err)
	}
	next := *s.state
	next.NativeSourceTurn = cloneNativeSourceTurn(s.state.NativeSourceTurn)
	next.NativeSourceTurn.Events.Queue = append(next.NativeSourceTurn.Events.Queue, NativeSourceEvent{Kind: NativeSourceEventCreatedArmy})
	if _, ok := p.dirtySlots(next, s.runtime); ok {
		t.Fatal("unexpected birth witness inherited private scheduler admission")
	}
	next.NativeSourceTurn.Scheduler.Slots[31].Work = &NativeSourceSchedulerWork{}
	want, got := validateNativeSourceTurn(next, s.runtime), p.validateTurn(next, s.runtime)
	if !p.disabled || want == nil || got == nil || got.Error() != want.Error() {
		t.Fatalf("unexpected FIFO write must reopen cold: scoped %v, cold %v, disabled %v", got, want, p.disabled)
	}
}

func TestSchedulerProducerAdmissionMatchesColdHeldRun(t *testing.T) {
	for _, pre := range []bool{false, true} {
		fixture := func() *nativeSourceResolutionSession {
			s := beginSchedulerCapture(t)
			if pre {
				h := s.state.NativeSourceTurn
				h.Generation--
				h.Events.Current.CallbackFrameGeneration--
				h.Events.Current.CallbackOrdinal--
				h.Events.Current.Callback = NativeSourceCallbackConsiderNuclearWar
			}
			return s
		}
		hot, cold := fixture(), fixture()
		if newSchedulerProducerFrontier(context.Background(), hot) == nil {
			t.Fatal("held producer did not open")
		}
		ctx, cancel := context.WithCancel(context.Background())
		if newSchedulerProducerFrontier(ctx, hot) != nil {
			t.Fatal("borrowed origin opened private scheduler admission after rebinding to background")
		}
		cancel()
		hot.dispatchAdmission = openClosedDispatchAdmission(context.Background(), hot)
		expected, wantErr := cold.runSchedulerMatchingPrefix(callbackNeedsAdmission, true)
		actual, gotErr := hot.runSchedulerMatchingPrefix(callbackNeedsAdmission, true)
		if wantErr != nil || gotErr != nil || !reflect.DeepEqual(expected, actual) || !reflect.DeepEqual(*cold.state, *hot.state) {
			t.Fatalf("held run pre=%v: scoped %v, cold %v", pre, gotErr, wantErr)
		}
	}
}
