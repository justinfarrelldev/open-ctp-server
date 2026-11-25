package engine

import (
	"bytes"
	"reflect"
)

// Own the callback's complete world/rules BEFORE the first borrowed Err call.
// The returned check does not admit a callback/body; it only rejects changed
// original roots after the real handler has done its normal source validation.
// No world-dependent permission or completion is cached by this helper.
func (s *nativeSourceResolutionSession) ownedCallbackTrial() (*nativeSourceResolutionSession, func() error, error) {
	if err := s.checkRoots(); err != nil {
		return nil, nil, err
	}
	if s.state.NativePhysicalOrderError != nil {
		return nil, nil, s.state.NativePhysicalOrderError
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	baseline, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return nil, nil, err
	}
	traceBefore := State{}
	copyAIObservationTrace(&traceBefore, *s.state)
	actor := s.actor
	value, err := copyJSONValue(reflect.ValueOf(*s.state))
	if err != nil {
		return nil, nil, err
	}
	owned := value.Interface().(State)
	copyAIObservationTrace(&owned, *s.state)
	actual, err := runtimeRulesForState(owned)
	if err != nil {
		return nil, nil, err
	}
	if actual == nil || !reflect.DeepEqual(*actual, *s.runtime) {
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
		after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
		if err != nil {
			return err
		}
		if actor != s.actor || !bytes.Equal(baseline, after) || !reflect.DeepEqual(*actual, *s.runtime) || !reflect.DeepEqual(traceBefore.AIObservationTrace, s.state.AIObservationTrace) || s.state.NativePhysicalOrderError != nil {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	return &trial, check, nil
}
