package engine

import "bytes"

// This dispatcher is an authoritative headless server, not a retail DirectPlay
// client. Server phase modes are NOT g_network.IsActive. UI selection/autosave,
// game sounds and retail packet synchronization have no canonical server state;
// persistence/transport belong to the enclosing service/CAS. Never accept a
// caller-supplied role flag as authority for completing this source callback.
//
// PlayerEvent.cpp295–387: the contact/war predicate only calls Score::
// AddYearAtPeace, which is literally empty (Score.cpp69). Eliding that pure read
// avoids both inventing score history and reading unnecessary foreign state.
// The non-client FinishBuildPhase TAIL insertion is mandatory and observable.
func (s *nativeSourceResolutionSession) runFinishBeginEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackFinishBegin, "FinishBeginTurn", NativeSourceEventFinishBuildPhase)
}

// PlayerEvent.cpp624–644: the server has no active retail network client;
// append StartMovePhase at TAIL, never inline and never via a phase-mode flag.
func (s *nativeSourceResolutionSession) runFinishBuildPhaseEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackFinishBuildPhase, "FinishBuildPhase", NativeSourceEventStartMovePhase)
}

// PlayerEvent.cpp646–683: robot-specific block is commented out; the real
// non-client branch appends AIFinishBeginTurn. Governor work is NOT performed
// or claimed here; the next actual callback must execute its source body.
func (s *nativeSourceResolutionSession) runStartMovePhaseEvent() error {
	return s.runSourcePhaseTailEvent(NativeSourceCallbackStartMovePhase, "StartMovePhase", NativeSourceEventAIFinishBegin)
}

func (s *nativeSourceResolutionSession) runSourcePhaseTailEvent(callback NativeSourceCallbackKind, scriptEvent string, next NativeSourceEventKind) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) {
		return ErrNativeSourceFrameUnavailable
	}
	before, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if !nativeSourcePlayerScriptsExclude(s.runtime, scriptEvent) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, callback)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, callback, s.actor); err != nil {
		return err
	}
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: next, Actor: s.actor}); err != nil {
		return err
	}
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return err
	}
	if !bytes.Equal(before, after) {
		return ErrNativeSourceFrameUnavailable
	}
	*s.state = *trial.state
	return nil
}
