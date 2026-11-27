package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestHeldSchedulerEntryFailureKeepsConsumedProducer(t *testing.T) {
	cold, scoped := beginSchedulerCapture(t), beginSchedulerCapture(t)
	for _, s := range []*nativeSourceResolutionSession{cold, scoped} {
		s.state.NativeSourceTurn.StopPlayer = nil
	}
	scoped.dispatchAdmission = openClosedDispatchAdmission(context.Background(), scoped)
	_, want := cold.runSchedulerMatchingPrefix(callbackNeedsAdmission, true)
	_, got := scoped.runSchedulerMatchingPrefix(callbackNeedsAdmission, true)
	events := scoped.state.NativeSourceTurn.Events
	if want == nil || got == nil || want.Error() != got.Error() || !reflect.DeepEqual(*scoped.state, *cold.state) || events.Current != nil || len(events.Queue) == 0 || events.Queue[0].Kind != NativeSourceEventProcessMatches || scoped.state.NativeSourceTurn.Director.Held != nil {
		t.Fatalf("got %v / cold %v, current %v, queue %#v", got, want, events.Current, events.Queue)
	}
}

func TestHeldSchedulerUnrestrictedFactoryRechecksForeignSlotAfterResult(t *testing.T) {
	s := beginSchedulerCapture(t)
	s.processing = false
	var cold error
	calls := 0
	s.sources.PrepareNativePolicyResult = func(world State, req NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		calls++
		if req.SourceCallback.Callback != NativeSourceCallbackMatchResources {
			t.Fatalf("callback %s", req.SourceCallback.Callback)
		}
		result, err := NewNativePolicyDecision(req, NativeParticipantPolicyUnavailable, nil)
		world.NativeSourceTurn.Scheduler.Slots[31].Work = &NativeSourceSchedulerWork{}
		cold = ValidateNativeSourceCallbackReference(world, *req.SourceCallback, req.SourceCallback.Callback, req.Cursor.PlayerID)
		return result, err
	}
	got, err := s.runInline()
	if got != nil || cold == nil || err == nil || err.Error() != cold.Error() || calls != 1 {
		t.Fatalf("got %v/%v, cold %v, calls %d", got, err, cold, calls)
	}
}
