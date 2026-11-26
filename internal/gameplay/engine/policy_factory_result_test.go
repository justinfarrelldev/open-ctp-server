package engine

import (
	"bytes"
	"testing"
)

// A clone that normalizes an empty command payload to nil must not hide a
// factory edit. Compare the actual request before detaching proposal data.
func TestPolicyDecisionRejectsNormalizedRequestEdit(t *testing.T) {
	s := unrankedMatchingFixture(t)
	src := Sources{PrepareNativePolicyResult: func(_ State, req NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		req.Command.Payload = []byte{}
		return NewNativePolicyDecision(req, NativeParticipantPolicyKnownNone, nil)
	}}
	if a, err := requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, src, nativeParticipantReadPlan); a != nil || err == nil {
		t.Fatal("admitted altered empty payload")
	}
}

func TestDeferredPolicyOwnsBodyAndRejectsPriorRequest(t *testing.T) {
	s := unrankedMatchingFixture(t)
	var saved *NativePolicyFactoryResult
	src := Sources{PrepareNativePolicyResult: func(_ State, req NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		if saved != nil {
			return saved, nil
		}
		b := NativeParticipantPolicyBody{Type: CommandSetPublicWorksRate, CommandID: "proposal", Payload: []byte(`{"public_works_percent":30}`), Work: &AIWorkTransition{}}
		r, err := NewNativePolicyDecision(req, NativeParticipantPolicyProposeBody, &b)
		if err != nil {
			return nil, err
		}
		saved = r
		b.Payload[0] = '!'
		b.Work.ExpectedSequence = 123
		return r, nil
	}}
	run := func() (*NativeParticipantProgressAdmission, error) {
		return requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, src, nativeParticipantReadPlan)
	}
	a, e := run()
	if e != nil {
		t.Fatal(e)
	}
	cmd, e := a.PlannedCommand()
	if e != nil || !bytes.Equal(cmd.Payload, []byte(`{"public_works_percent":30}`)) || cmd.AI.ExpectedSequence != 0 {
		t.Fatal("factory retained proposal data", cmd, e)
	}
	if a, e = run(); e == nil || a != nil {
		t.Fatal("decision from identical previous request accepted")
	}
}

func TestPolicyDecisionChecksLiveWorldAfterFactory(t *testing.T) {
	s := unrankedMatchingFixture(t)
	legacy := Sources{PrepareNativeParticipantProgress: func(state State, req NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
		return NewNativeParticipantPolicyAdmission(req, NativeParticipantPolicyKnownNone, nil)
	}}
	damage := false
	source := Sources{PrepareNativePolicyResult: func(state State, req NativeParticipantProgressRequest) (*NativePolicyFactoryResult, error) {
		r, err := NewNativePolicyDecision(req, NativeParticipantPolicyKnownNone, nil)
		if damage {
			state.NativeSourceTurn.Scheduler.Slots[31].NewGoals = nil
		}
		return r, err
	}}
	run := func(src Sources) (*NativeParticipantProgressAdmission, error) {
		return requestNativeSourcePolicy(*s.state, s.actor, nil, s.runtime, src, nativeParticipantReadPlan)
	}
	cost := func(src Sources) float64 {
		return testing.AllocsPerRun(3, func() {
			a, e := run(src)
			if e != nil || a.disposition != NativeParticipantPolicyKnownNone {
				t.Fatal(e)
			}
		})
	}
	a, b := cost(source), cost(legacy)
	t.Logf("post-factory policy allocations: %.0f vs %.0f", a, b)
	if a >= b {
		t.Fatal("policy result repeated post-factory admission")
	}
	damage = true
	if a, e := run(source); e == nil || a != nil {
		t.Fatal("decision survived corruption of unrelated slot")
	}
}
