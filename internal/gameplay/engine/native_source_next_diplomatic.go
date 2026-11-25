package engine

import (
	"errors"
	"fmt"
	"math"
	"reflect"
)

// Diplomat::BeginTurn745–763/NextDiplomaticState3796: normal foreign source
// slots, mutual HasContactWith, reset best state and append GLOBAL TAIL work.
// This never runs the deferred selector or changes a per-peer diplomacy policy.
func (session *nativeSourceResolutionSession) nextDiplomaticPolicies() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	state := session.state
	ref, err := CurrentNativeSourceCallbackReference(*state, session.actor, NativeSourceCallbackNextDiplomatic)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*state); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(state, session.actor)
	if row == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastStrategicReset == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.PolicyCandidates.LastStrategicReset
	if prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration == math.MaxUint64 || prior.FrameGeneration+1 != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if row.PolicyCandidates.LastDiplomaticSchedule != nil && reflect.DeepEqual(*row.PolicyCandidates.LastDiplomaticSchedule, ref) {
		return false, fmt.Errorf("source diplomatic scheduling already applied")
	}
	cohort, err := nativeDiplomaticParticipantCohort(*state)
	if err != nil {
		return false, err
	}
	events := []NativeSourceEvent{}
	for _, peer := range cohort {
		if *peer.NativeIndex <= 0 || peer.ID == session.actor {
			continue
		}
		contact, err := nativeFairDiplomaticContact(session.ctx, *state, session.actor, peer.ID, session.runtime)
		if errors.Is(err, errNativeWonderEffectUnavailable) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !contact {
			continue
		}
		reverse, err := nativeFairDiplomaticContact(session.ctx, *state, peer.ID, session.actor, session.runtime)
		if errors.Is(err, errNativeWonderEffectUnavailable) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !reverse {
			continue
		}
		events = append(events, NativeSourceEvent{Kind: NativeSourceEventNextDiplomaticState, Actor: session.actor, SubjectID: peer.ID})
	}
	candidate := *state
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(state.NativeDiplomacy)
	caches := nativeDiplomaticParticipantFor(&candidate, session.actor).PolicyCandidates
	// With no call to NextDiplomaticState the previous best is untouched; an
	// old missing value must not be hydrated to a fabricated bad-state literal.
	if len(events) != 0 {
		caches.Diplomatic = badNativeDiplomaticAIState()
		caches.LastDiplomaticSelection = nil
		caches.DiplomaticIncomplete = false
	}
	// A deferral describes only the old scheduled batch, not a selected
	// effective policy. Retire it even when this batch has no visits.
	caches.LastDiplomaticDeferral = nil
	caches.LastDiplomaticSchedule = copyMapValue(&ref)
	handler := *session
	handler.state = &candidate
	handler.processing = true
	if err := handler.insertBatch(nativeSourceTail, events); err != nil {
		return false, err
	}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackDiplomatIncursion); err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return false, err
	}
	if err := session.ctx.Err(); err != nil {
		return false, err
	}
	state.NativeDiplomacy, state.NativeSourceTurn = candidate.NativeDiplomacy, candidate.NativeSourceTurn
	return true, nil
}
