package engine

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Own the callback's complete world/rules BEFORE the first borrowed Err call.
// The returned check does not admit a callback/body; it only rejects changed
// original roots after the real handler has done its normal source validation.
// No world-dependent permission or completion is cached by this helper.
func (s *nativeSourceResolutionSession) ownedCallbackTrial() (*nativeSourceResolutionSession, func() error, error) {
	return s.callbackTrialWithRules(runtimeRulesForState)
}

func (s *nativeSourceResolutionSession) callbackTrialWithRules(load func(State) (*rules.RuntimeRules, error)) (*nativeSourceResolutionSession, func() error, error) {
	if err := s.checkRoots(); err != nil {
		return nil, nil, err
	}
	if s.state.NativePhysicalOrderError != nil {
		return nil, nil, s.state.NativePhysicalOrderError
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	baseline, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return nil, nil, err
	}
	traceBefore := State{}
	copyAIObservationTrace(&traceBefore, *s.state)
	actor := s.actor
	owned, err := copyOwnedStateFields(*s.state)
	if err != nil {
		return nil, nil, err
	}
	copyAIObservationTrace(&owned, *s.state)
	actual, err := load(owned)
	if err != nil {
		return nil, nil, err
	}
	if actual == nil || !rules.EqualRuntimeRules(actual, s.runtime) {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	trial := *s
	trial.state = &owned
	trial.runtime = actual
	if err = s.check(); err != nil {
		return nil, nil, err
	}
	check := func() error {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		if err := s.checkRoots(); err != nil {
			return err
		}
		same, err := baseline.matches(*s.state, s.runtime)
		if err != nil {
			return err
		}
		if actor != s.actor || !same || !rules.EqualRuntimeRules(actual, s.runtime) || !reflect.DeepEqual(traceBefore.AIObservationTrace, s.state.AIObservationTrace) || s.state.NativePhysicalOrderError != nil {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	return &trial, check, nil
}

// Keep non-yielding callback steps in one owned transaction. A step may write
// only the trial; it must not call a borrowed factory or retain the trial
// after publication. At former copy boundaries renew every written branch
// whose codec can reject or change the representation.
// Only runs that cannot publish or write nested runtime values may select
// readOnlyRuntimeForState. Other runs receive detached compiled rules.
func (s *nativeSourceResolutionSession) runOwnedCallbacks(load func(State) (*rules.RuntimeRules, error), run func(*nativeSourceResolutionSession) error) error {
	trial, unchanged, err := s.callbackTrialWithRules(load)
	if err != nil {
		return err
	}
	if err := run(trial); err != nil {
		return err
	}
	if err := unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

// A private batch yields back to runInline at any stop boundary. This is not
// permission to enter the next event; actual entry and validation still run.
func (s *nativeSourceResolutionSession) canContinueCallbackRun() bool {
	p := s.state.NativeSourceTurn.Events
	return s.purpose != nativeParticipantConstructCity && p.SelectedActor == s.actor && p.Pause == "" && !NativeSourceProposalWaiting(*s.state, s.actor)
}

// Inside an already guarded world, reapply ownership/codec normalization to
// the written turn branch. Only use for handlers whose other writes cannot
// change any representation or trigger a codec error (e.g. vision bits).
func (s *nativeSourceResolutionSession) renewOwnedSourceTurn() error {
	turn, err := copyOwnedSourceTurnFields(s.state.NativeSourceTurn)
	if err == nil {
		s.state.NativeSourceTurn = turn
	}
	return err
}

func (trial *nativeSourceResolutionSession) renewOwnedDiplomacy() error {
	if trial.state.NativeDiplomacy == nil {
		return nil
	}
	v, err := ownedStateCopier.CopyReflect(reflect.ValueOf(trial.state.NativeDiplomacy))
	if err == nil {
		trial.state.NativeDiplomacy = v.Interface().(*NativeDiplomacyState)
	}
	return err
}
