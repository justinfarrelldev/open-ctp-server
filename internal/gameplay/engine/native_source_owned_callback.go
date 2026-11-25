package engine

import (
	"bytes"
	"reflect"
)

// These closed-object decoders only check field names and required non-null
// values before doing ordinary decoding. Their typed fields cannot generate
// duplicate/unknown keys, and the nullable required fields are checked below.
// Leave all nested work/evaluation codecs and their byte bounds intact. If
// any of these envelope decoders gains value validation, keep it in the copy
// path or extend the typed check and the codec-equivalence tests together.
var nativeSourceCallbackStateCopier = ownedStateCopier.WithFieldsOnly(
	reflect.TypeFor[*NativeSourceTurnState](), reflect.TypeFor[NativeSourceTurnState](),
	reflect.TypeFor[*NativeSourceSchedulerState](), reflect.TypeFor[NativeSourceSchedulerState](),
	reflect.TypeFor[NativeSourceSchedulerSlot](), reflect.TypeFor[NativeSourceGoal](),
)

func copyNativeSourceCallbackState(state State) (State, error) {
	copier := nativeSourceCallbackStateCopier
	if turn := state.NativeSourceTurn; turn != nil && turn.Scheduler != nil {
		slots := turn.Scheduler.Slots
		if slots == nil {
			copier = ownedStateCopier
		}
		for _, slot := range slots {
			if slot.Goals == nil || slot.NewGoals == nil {
				copier = ownedStateCopier
				break
			}
		}
	}
	value, err := copier.CopyReflect(reflect.ValueOf(state))
	if err != nil {
		return State{}, err
	}
	return value.Interface().(State), nil
}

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
	owned, err := copyNativeSourceCallbackState(*s.state)
	if err != nil {
		return nil, nil, err
	}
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
