package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// ControllerFrontierRead is detached observation data, not an admission for
// execution. Keep the two errors separate: projection and program selection
// precede the matching getter at the service boundary.
type ControllerFrontierRead struct {
	Reference      *NativeSourceCallbackReference
	ReferenceError error
	Options        NativeSourceMatchOptions
	OptionsError   error
}

// ValidateAndReadControllerFrontier performs the ordinary full state admission
// before observing this same input. No callback, context poll or writer runs
// between admission and the dependent operations. No mutable reader escapes.
func ValidateAndReadControllerFrontier(state State, actor string) (out ControllerFrontierRead, err error) {
	r, err := readOnlyRuntimeForState(state)
	if err != nil {
		return out, err
	}
	if err = validateStateWithRuntime(state, r); err != nil {
		return out, err
	}
	h := state.NativeSourceTurn
	if r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || h == nil || h.Events == nil {
		return out, nil
	}
	p := h.Events
	if p.Current == nil || p.SelectedActor != actor || p.Pause == NativeSourcePauseAwaitOutcome {
		return out, nil
	}
	if state.NativeSourcePreflight {
		out.ReferenceError = ErrNativeSourceFrameUnavailable
		return out, nil
	}
	ref, err := callbackReferenceForValidatedTurn(state, actor, p.Current.Callback, r)
	if err != nil {
		out.ReferenceError = err
		return out, nil
	}
	out.Reference = &ref
	if ref.Callback == NativeSourceCallbackMatchResources {
		out.Options, out.OptionsError = matchOptionsAtReference(state, ref, r)
	}
	return out, nil
}
