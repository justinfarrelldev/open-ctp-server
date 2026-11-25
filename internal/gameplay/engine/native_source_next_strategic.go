package engine

import (
	"fmt"
	"math"
	"reflect"
)

// NextStrategicState3643 is scheduling, not the later policy-selection event.
// Only source personality ORDINAL0 directly SetStrategy(STRATEGY_BARBARIAN).
func (session *nativeSourceResolutionSession) nextStrategicPolicy() error {
	if err := session.check(); err != nil {
		return err
	}
	state := session.state
	ref, err := CurrentNativeSourceCallbackReference(*state, session.actor, NativeSourceCallbackNextStrategic)
	if err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*state); err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(state, session.actor)
	if row == nil || row.BeginCaches == nil || row.BeginCaches.LastReset == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if row.PolicyCandidates != nil && row.PolicyCandidates.LastStrategicReset != nil && reflect.DeepEqual(*row.PolicyCandidates.LastStrategicReset, ref) {
		return fmt.Errorf("source strategic scheduling already applied")
	}
	reset := row.BeginCaches.LastReset
	if reset.Actor != ref.Actor || reset.EventActor != ref.EventActor || reset.EventSerial != ref.EventSerial || reset.PlayerRound != ref.PlayerRound || reset.ParticipantInvocation != ref.ParticipantInvocation || reset.FrameGeneration == math.MaxUint64 || reset.FrameGeneration+1 != ref.FrameGeneration {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	nationID := nationForPlayer(*state, session.actor)
	nation := nationForID(state, nationID)
	if nation == nil || nation.NativeIdentity == nil || nation.NativeParticipant == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	program, err := session.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	personality, known := program.Record("Personality", nation.NativeIdentity.PersonalityID)
	if !known {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	candidate := *state
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(state.NativeDiplomacy)
	owned := nativeDiplomaticParticipantFor(&candidate, session.actor)
	if owned.PolicyCandidates == nil {
		owned.PolicyCandidates = &NativeDiplomaticPolicyCandidates{Version: nativeDiplomaticPolicyCandidatesVersion}
	}
	owned.PolicyCandidates.Strategic = []NativeDiplomaticAIState{}
	owned.PolicyCandidates.LastStrategicSelection = nil
	owned.PolicyCandidates.StrategicIncomplete = false
	owned.PolicyCandidates.LastStrategicReset = copyMapValue(&ref)
	if personality.Ordinal == 0 {
		strategy, err := program.NewRetainedStrategy("STRATEGY_BARBARIAN")
		if err != nil {
			return err
		}
		candidate.Nations = append([]Nation{}, state.Nations...)
		target := nationForID(&candidate, nationID)
		target.NativeParticipant = cloneNativeParticipantCursor(target.NativeParticipant)
		target.NativeParticipant.CurrentStrategy = strategy
		if err := validateNativeParticipantCursors(candidate); err != nil {
			return err
		}
	} else {
		handler := *session
		handler.state = &candidate
		handler.processing = true
		if err := handler.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventNextStrategicState, Actor: session.actor}); err != nil {
			return err
		}
	}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackNextDiplomatic); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return err
	}
	if err := session.ctx.Err(); err != nil {
		return err
	}
	state.NativeDiplomacy, state.NativeSourceTurn, state.Nations = candidate.NativeDiplomacy, candidate.NativeSourceTurn, candidate.Nations
	return nil
}
