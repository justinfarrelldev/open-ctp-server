package engine

import (
	"context"
	"reflect"
)

// The prepared PRE/PRIMARY run only advances the private policy event. No
// selection, motivation writer or caller code runs between these ordinals.
func (s *nativeSourceResolutionSession) advancePolicyCallbacks(trial *nativeSourceResolutionSession, callbacks ...NativeSourceCallbackKind) error {
	uninterrupted := s.ctx == context.Background() && trial.ctx == context.Background()
	admission := frameNeedsAdmission
	for i, callback := range callbacks {
		if err := s.pollContext(); err != nil {
			return err
		}
		prior := trial.state.NativeSourceTurn
		var err error
		if admission == frameNeedsAdmission && uninterrupted {
			err = trial.callbackDispatchAdmission().ordinal(trial.state, callback)
		} else {
			err = enterSourceCallbackWithAdmission(trial.state, callback, admission)
		}
		if err != nil {
			return err
		}
		admission = frameNeedsAdmission
		if i+1 < len(callbacks) && uninterrupted && prior != trial.state.NativeSourceTurn && policyOrdinalOnly(prior.Events, trial.state.NativeSourceTurn.Events) && schedulerFIFOWithoutProposals(*trial.state) {
			admission = frameAfterPolicyOrdinal
		}
	}
	return nil
}

// Frame entry validated the new generation before the ordinal writer cloned
// Events. Do not inherit that scheduler result across any additional change,
// including writer normalization of an unrelated queue or combat record.
func policyOrdinalOnly(before, after *NativeSourceEventFrontier) bool {
	if before == nil || after == nil || before.Current == nil || after.Current == nil {
		return false
	}
	switch before.Current.Kind {
	case NativeSourceEventNextStrategicState, NativeSourceEventComputeMotivations:
	default:
		return false
	}
	return callbackOrdinalOnly(before, after)
}

func callbackOrdinalOnly(before, after *NativeSourceEventFrontier) bool {
	want := *before
	e := *want.Current
	e.Callback, e.CallbackOrdinal, e.CallbackFrameGeneration = after.Current.Callback, after.Current.CallbackOrdinal, after.Current.CallbackFrameGeneration
	want.Current = &e
	return reflect.DeepEqual(&want, after)
}
