package engine

import "testing"

// Reference path: the original matching input, frame creation, and immediate
// second frame admission, without any intervening actions.
func separateMatchCallback(s *nativeSourceResolutionSession, kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	if err := nativeSourceUnrankedMatchInputs(*s.state, s.actor, s.runtime); err != nil {
		return NativeSourceCallbackReference{}, err
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, kind)
	if err != nil {
		return NativeSourceCallbackReference{}, err
	}
	return ref, ValidateNativeSourceCallbackReference(*s.state, ref, kind, s.actor)
}
func TestNativeSourceMatchCallbackAdmission(t *testing.T) {
	s := unrankedMatchingFixture(t)
	kind := NativeSourceCallbackProcessSquadChanges
	want, err := separateMatchCallback(s, kind)
	if err != nil {
		t.Fatal(err)
	}
	measure := func(f func(*nativeSourceResolutionSession, NativeSourceCallbackKind) (NativeSourceCallbackReference, error)) float64 {
		return testing.AllocsPerRun(6, func() {
			got, e := f(s, kind)
			if got != want || e != nil {
				t.Fatal(got, e)
			}
		})
	}
	reference := measure(separateMatchCallback)
	current := measure((*nativeSourceResolutionSession).admitMatchCallback)
	t.Logf("allocations: separate %.0f, current %.0f", reference, current)
	if current >= reference*.8 {
		t.Errorf("matching callback repeated history admission: %.0f allocations vs %.0f separate", current, reference)
	}
	// Same revision, generation and active actor, corrupt an unrelated slot.
	h := s.state.NativeSourceTurn
	h.Scheduler.Slots[2].NewGoals = append(h.Scheduler.Slots[2].NewGoals, NativeSourceGoal{})
	for _, f := range []func(*nativeSourceResolutionSession, NativeSourceCallbackKind) (NativeSourceCallbackReference, error){separateMatchCallback, (*nativeSourceResolutionSession).admitMatchCallback} {
		if _, err := f(s, kind); err == nil {
			t.Fatal("accepted foreign slot history")
		}
	}
}

func TestSourcePolicyRejectsHistoryChangedAfterFactoryAdmission(t *testing.T) {
	s := unrankedMatchingFixture(t)
	if s.state.AIControl == nil {
		t.Fatal("fixture has no controller")
	}
	called := false
	s.sources.PrepareNativeParticipantProgress = func(state State, req NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		a, err := NewNativeParticipantPolicyAdmission(req, NativeParticipantPolicyKnownNone, nil)
		if err != nil {
			t.Fatal(err)
		}
		called = true
		state.NativeSourceTurn.Scheduler.Slots[2].NewGoals = []NativeSourceGoal{{}}
		return a, nil
	}
	a, err := requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, s.sources, nativeParticipantReadPlan)
	if !called || a != nil || err == nil {
		t.Fatal("accepted history changed after policy admission", called, err)
	}
}

func TestOwnNativeSourceMatchingTaskRequiresScheduler(t *testing.T) {
	s := unrankedMatchingFixture(t)
	if err := s.runUnrankedSquadChangesInTrial(); err != nil {
		t.Fatal(err)
	}
	s.state.NativeSourceTurn.Scheduler = nil
	if task, err := OwnNativeSourceMatchingTask(*s.state, s.actor); err == nil || task != nil {
		t.Fatal("returned task without scheduler history", task, err)
	}
}

func TestMatchCallbackSingleSchedulerAdmission(t *testing.T) {
	s := unrankedMatchingFixture(t)
	kind := NativeSourceCallbackProcessSquadChanges
	measure := func(f func() (NativeSourceCallbackReference, error)) float64 {
		return testing.AllocsPerRun(4, func() {
			ref, err := f()
			if err != nil || ref.Callback != kind {
				t.Fatal(ref, err)
			}
		})
	}
	old := measure(func() (NativeSourceCallbackReference, error) {
		if err := nativeSourceUnrankedMatchInputs(*s.state, s.actor, s.runtime); err != nil {
			t.Fatal(err)
		}
		return CurrentNativeSourceCallbackReference(*s.state, s.actor, kind)
	})
	got := measure(func() (NativeSourceCallbackReference, error) { return s.admitMatchCallback(kind) })
	t.Logf("combined %.0f allocations vs %.0f", got, old)
	if got >= old {
		t.Fatal("repeated scheduler validation")
	}
}
