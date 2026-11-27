package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A pending end cause, not a saved completion/grant. With EventSerial0 it is
// the actual DQITEM_ENDTURN; dh_endTurn finishes that item and replaces it with
// the exact queued EndTurn GEV binding. Cause is the final matching callback.
type NativeSourceEndTurnAction struct {
	Actor       string                        `json:"actor"`
	Cause       NativeSourceCallbackReference `json:"cause"`
	EventSerial uint64                        `json:"event_serial"`
}

func (a *NativeSourceEndTurnAction) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceEndTurnAction
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*a = NativeSourceEndTurnAction(next)
	return nil
}

func validateNativeSourceDirectorEnd(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceDirectorEnd()
}

func (read *participantValidationRead) validateNativeSourceDirectorEnd() error {
	state, runtime := *read.state, read.runtime
	h := state.NativeSourceTurn
	if h == nil || h.Director == nil || h.Director.End == nil {
		return nil
	}
	a := h.Director.End
	if h.Events == nil || h.Events.SelectedActor != a.Actor || h.StopPlayer == nil || h.Director.GameActions == nil || h.Director.GameActions.Count < 0 || h.Director.GameActions.EndTurnRequested != (h.Director.GameActions.Count > 0) || h.Director.Held != nil || len(h.Director.Queue) != 0 || runtime == nil || runtime.NativeController == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	player, known := playerByIDValue(state, a.Actor)
	cursor, err := read.cursor(a.Actor)
	if err != nil {
		return err
	}
	cycles, err := nativeSourceMatchingCycles(runtime)
	if err != nil {
		return err
	}
	r := a.Cause
	if !known || player.Controller != ControllerAI || player.NativeIndex == nil || *h.StopPlayer == int32(*player.NativeIndex) || cursor == nil || cursor.SourceRound == nil || r.Version != rules.NativeSourceEventsVersion || r.RulesHash != state.Rules.ContentHash || r.ProgramHash != runtime.NativeController.CatalogHash || r.NativeIdentityHash != cursor.NativeIdentityHash || r.Actor != a.Actor || r.EventActor != a.Actor || r.EventKind != NativeSourceEventProcessMatches || r.Callback != NativeSourceCallbackMatchResources || r.CallbackOrdinal != 1 || r.MatchCycle != cycles-1 || r.SubjectID != "" || r.FrameStage != NativeSourceStageCallback || r.PlayerRound != *cursor.SourceRound || r.FrameTurn != state.Phase.Turn || r.ParticipantInvocation != cursor.Invocation || r.FrameGeneration == 0 || r.FrameGeneration > h.Generation || r.EventSerial == 0 || r.EventSerial >= h.Events.NextSerial {
		return fmt.Errorf("Director end lost actual final matching cause")
	}
	if h.Director.GameActions.Count > 0 {
		if a.EventSerial != 0 {
			return ErrNativeSourceFrameUnavailable
		}
		count := int32(0)
		pending := append([]NativeSourceEvent{}, h.Events.Queue...)
		if h.Events.Current != nil {
			pending = append(pending, *h.Events.Current)
		}
		for _, event := range pending {
			if event.Kind == NativeSourceEventBeginTurnExecute && event.Actor == a.Actor && event.Serial > r.EventSerial {
				count++
			}
		}
		if c := h.Events.Combat; c != nil && c.Actor == a.Actor && c.Generation == r.FrameGeneration && c.CommandID == NativeStrategicOpportunityCommandID(r) {
			count += nativeCombatPendingCount(c)
		}
		if count != h.Director.GameActions.Count {
			return fmt.Errorf("Director wait lost actual pending army GEVs")
		}
	}
	if a.EventSerial != 0 {
		if a.EventSerial <= r.EventSerial || a.EventSerial >= h.Events.NextSerial {
			return ErrNativeSourceFrameUnavailable
		}
		found := false
		pending := h.Events.Queue
		if h.Events.Current != nil {
			pending = append(append([]NativeSourceEvent{}, pending...), *h.Events.Current)
		}
		for _, event := range pending {
			if event.Serial == a.EventSerial && event.Actor == a.Actor && event.Kind == NativeSourceEventEndTurn {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("Director end lost actual EndTurn GEV")
		}
	}
	return nil
}

func (s *nativeSourceResolutionSession) requestSourceDirectorEnd(ref NativeSourceCallbackReference) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackMatchResources, s.actor); err != nil {
		return err
	}
	d := s.state.NativeSourceTurn.Director
	if d == nil || d.End != nil || d.GameActions == nil || d.GameActions.Count < 0 || d.GameActions.EndTurnRequested {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// AddEndTurn2237: pending actions retain the real request until the
	// final DecrementPendingGameActions3050 retries it. No queued end GEV yet.
	d.GameActions.EndTurnRequested = d.GameActions.Count > 0
	d.End = &NativeSourceEndTurnAction{Actor: s.actor, Cause: ref}
	return validateNativeSourceDirectorEnd(*s.state, s.runtime)
}

func (s *nativeSourceResolutionSession) dispatchSourceDirectorEnd() error {
	if err := s.check(); err != nil {
		return err
	}
	h := s.state.NativeSourceTurn
	if !s.processing || h.Stage != NativeSourceStageDispatch || h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Director == nil || h.Director.End == nil || h.Director.End.EventSerial != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceDirectorEnd(*s.state, s.runtime); err != nil {
		return err
	}
	trial, err := s.cloneActorTrial(0)
	if err != nil {
		return err
	}
	serial := trial.state.NativeSourceTurn.Events.NextSerial
	if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventEndTurn, Actor: s.actor}); err != nil {
		return err
	}
	trial.state.NativeSourceTurn.Director.End.EventSerial = serial
	if err := validateNativeSourceTurn(*trial.state, s.runtime); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func nativeSourceDirectorEndBody(state State, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) error {
	if ref.EventKind != NativeSourceEventEndTurn || ref.Callback != NativeSourceCallbackPlayerEnd {
		return ErrNativeSourceFrameUnavailable
	}
	scope, err := openNativeSourceCallbackScope(&state, ref.Actor, NativeSourceCallbackPlayerEnd)
	if err != nil {
		return err
	}
	if scope.ref != ref {
		return ErrNativeSourceFrameUnavailable
	}
	return scope.directorEndBody(runtime)
}

func (scope nativeSourceCallbackScope) directorEndBody(runtime *rules.RuntimeRules) error {
	state, ref := *scope.state, scope.ref
	if ref.EventKind != NativeSourceEventEndTurn || ref.Callback != NativeSourceCallbackPlayerEnd {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceDirectorEnd(state, runtime); err != nil {
		return err
	}
	d := state.NativeSourceTurn.Director
	if d == nil || d.End == nil || d.End.Actor != ref.Actor || d.End.EventSerial != ref.EventSerial {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
