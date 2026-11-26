package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCapturedPolicyGenerationAdvance(t *testing.T) {
	dir := os.Getenv("CTP_POLICY_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires captured policy callbacks")
	}
	for _, kind := range []NativeSourceEventKind{NativeSourceEventComputeMotivations, NativeSourceEventNextStrategicState} {
		t.Run(string(kind), func(t *testing.T) {
			raw, e := os.ReadFile(filepath.Join(dir, string(kind)+".json"))
			if e != nil {
				t.Fatal(e)
			}
			var s State
			if e = json.Unmarshal(raw, &s); e != nil {
				t.Fatal(e)
			}
			r, e := runtimeRulesForState(s)
			if e != nil {
				t.Fatal(e)
			}
			h := *s.NativeSourceTurn
			if h.Events.Current.Kind != kind {
				t.Fatal("bad capture")
			}
			h.Generation++
			candidate := s
			candidate.NativeSourceTurn = &h
			if e = validateNativeSourceTurn(candidate, r); e != nil {
				t.Fatal(e)
			}
			if !generationOnlyCallbackAdvance(s, &h) {
				t.Fatal("rechecking unchanged history at policy generation advance")
			}
			if e = enterNativeSourceFrameContext(context.Background(), &s, h.Stage, h.Actor, r); e != nil || *s.NativeSourceTurn != h {
				t.Fatal("different from full validator", e)
			}
		})
	}
}

func TestCapturedBeginTurnFrameCandidate(t *testing.T) {
	dir := os.Getenv("CTP_ECONOMIC_FRAME_CAPTURES")
	if dir == "" {
		t.Skip("requires established BeginTurn callback")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "begin-readiness.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s State
	if err = json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	r, err := readOnlyRuntimeForState(s)
	if err != nil {
		t.Fatal(err)
	}
	h := *s.NativeSourceTurn
	if err = validateNativeSourceTurn(s, r); err != nil {
		t.Fatal(err)
	}
	h.Generation++
	h.EnteredRevision, h.EnteredSequence = s.Revision, s.EventSequence
	next := s
	next.NativeSourceTurn = &h
	full := testing.AllocsPerRun(2, func() {
		if e := validateNativeSourceTurn(next, r); e != nil {
			t.Fatal(e)
		}
	})
	got := testing.AllocsPerRun(2, func() {
		v := s
		if e := enterValidatedNativeSourceFrame(context.Background(), &v, h.Stage, h.Actor, r); e != nil || *v.NativeSourceTurn != h {
			t.Fatalf("frame differs: %v", e)
		}
	})
	t.Logf("BeginTurn candidate allocations: %.0f full vs %.0f actual", full, got)
	if got >= full*.80 {
		t.Fatal("generation advance reopened unrelated slot history")
	}
}

func TestCapturedPolicyOrdinalAdvances(t *testing.T) {
	base := motivationRunCapture(t)
	callbacks := []NativeSourceCallbackKind{NativeSourceCallbackMotivationFearRank, NativeSourceCallbackMotivationPressAdvantage, NativeSourceCallbackMotivationEnlistFriends}
	run := func(ctx context.Context) (State, float64) {
		var state State
		n := testing.AllocsPerRun(2, func() {
			s := *base
			state = *base.state
			s.state = &state
			s.ctx = ctx
			if e := s.advancePolicyCallbacks(&s, callbacks...); e != nil {
				t.Fatal(e)
			}
		})
		return state, n
	}
	old, full := run(context.WithValue(context.Background(), struct{}{}, true))
	after, actual := run(context.Background())
	if !reflect.DeepEqual(old, after) {
		t.Fatal("policy ordinal writer changed")
	}
	t.Logf("policy ordinals %.0f full vs %.0f actual allocations", full, actual)
	if actual >= full*.75 {
		t.Fatal("reopened idle history between owned policy ordinals")
	}
}

func TestPolicyOrdinalOnlyRejectsQueueNormalization(t *testing.T) {
	before := NativeSourceEventFrontier{Current: &NativeSourceEvent{Kind: NativeSourceEventComputeMotivations}, Queue: []NativeSourceEvent{}}
	after := cloneNativeSourceEvents(&before)
	after.Current.Callback = NativeSourceCallbackMotivationPressAdvantage
	after.Current.CallbackOrdinal = 2
	after.Current.CallbackFrameGeneration = 10
	if !policyOrdinalOnly(&before, after) {
		t.Fatal("ordinal-only writer did not qualify")
	}
	before.Queue = nil
	if policyOrdinalOnly(&before, after) {
		t.Fatal("qualified queue normalization")
	}
	before.Queue = after.Queue
	after.Current.SubjectID = "changed"
	if policyOrdinalOnly(&before, after) {
		t.Fatal("qualified rebound event")
	}
}

func TestCapturedPolicyOrdinalRunReopensAfterPoll(t *testing.T) {
	s := motivationRunCapture(t)
	var afterFirst *NativeSourceTurnState
	s.ctx = directorPublicationPoll{context.Background(), func() error {
		h := s.state.NativeSourceTurn
		if h.Events.Current.Callback == NativeSourceCallbackMotivationFearRank {
			afterFirst = h
			h.Scheduler.Slots[31].NewGoals = []NativeSourceGoal{{}}
			s.ctx = context.Background()
		}
		return nil
	}}
	got := s.advancePolicyCallbacks(s, NativeSourceCallbackMotivationFearRank, NativeSourceCallbackMotivationPressAdvantage)
	want := validateNativeSourceTurn(*s.state, s.runtime)
	if afterFirst == nil || s.state.NativeSourceTurn != afterFirst || want == nil || got == nil || want.Error() != got.Error() {
		t.Fatalf("poll mutation crossed ordinal boundary: got %v want %v", got, want)
	}
}

func TestCapturedMixedPolicyOrdinalRunReopensAfterPoll(t *testing.T) {
	s := motivationRunCapture(t)
	assertMixedPolicyOrdinalPoll(t, s)
}

func TestMixedPolicyOrdinalRunReopensAfterPoll(t *testing.T) {
	trial := nativeSourceVisionQueue(t)
	current := trial.state.NativeSourceTurn.Events.Current
	current.Kind = NativeSourceEventComputeMotivations
	current.SubjectID = ""
	current.Callback, current.CallbackOrdinal, current.CallbackFrameGeneration = "", 0, 0
	assertMixedPolicyOrdinalPoll(t, trial)
}

func assertMixedPolicyOrdinalPoll(t *testing.T, trial *nativeSourceResolutionSession) {
	t.Helper()
	dispatcher := *trial
	var afterFirst *NativeSourceTurnState
	polls := 0
	dispatcher.ctx = directorPublicationPoll{context.Background(), func() error {
		polls++
		if polls == 2 {
			afterFirst = trial.state.NativeSourceTurn
			afterFirst.Scheduler.Slots[31].NewGoals = []NativeSourceGoal{{}}
		}
		return nil
	}}
	got := dispatcher.advancePolicyCallbacks(trial, NativeSourceCallbackMotivationFearRank, NativeSourceCallbackMotivationPressAdvantage)
	want := validateNativeSourceTurn(*trial.state, trial.runtime)
	if polls != 2 || afterFirst == nil || trial.state.NativeSourceTurn != afterFirst || afterFirst.Events.Current.Callback != NativeSourceCallbackMotivationFearRank || want == nil || got == nil || want.Error() != got.Error() {
		t.Fatalf("polls=%d got=%v want=%v", polls, got, want)
	}
}
