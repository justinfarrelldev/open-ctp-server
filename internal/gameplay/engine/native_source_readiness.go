package engine

import (
	"fmt"
	"math"
)

// Readiness is after Map/Diplomat/Gaia in the SAME unfinished BeginTurn.
// The source event frontier, not an extension of the legacy pre-Map phase
// array, owns this context. The retained cursor remains at its actual Map.
func validateNativeSourceReadiness(s State, actor string) (NativeSourceCallbackReference, error) {
	scope, err := openNativeSourceCallbackScope(&s, actor, NativeSourceCallbackBeginReadiness)
	if err != nil {
		return scope.ref, err
	}
	return scope.ref, scope.validateReadiness()
}

func (scope nativeSourceCallbackScope) validateReadiness() error {
	s, ref := *scope.state, scope.ref
	if err := validateNativeDiplomaticParticipants(s); err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(&s, ref.Actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration > math.MaxUint64-3 || prior.FrameGeneration+3 != ref.FrameGeneration {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	player, ok := playerByIDValue(s, ref.Actor)
	if !ok {
		return ErrNativeSourceFrameUnavailable
	}
	nation := nationForID(&s, player.NationID)
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.Phase != NativeParticipantPhaseMap || nation.NativeParticipant.Pending != nil {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func advanceNativeSourceReadiness(s *State, actor string) error {
	if _, err := validateNativeSourceReadiness(*s, actor); err != nil {
		return err
	}
	return enterSourceCallbackWithAdmission(s, NativeSourceCallbackBeginSliders, frameAlreadyAdmitted)
}

// Only the immediate, no-factory branches of readinessPolicy and sliderPolicy
// can carry their checked input through the read-only player/roster tests.
func (session *nativeSourceResolutionSession) completeAdmittedEconomicCallback(next NativeSourceCallbackKind) error {
	candidate := *session.state
	if err := enterSourceCallbackWithAdmission(&candidate, next, frameAlreadyAdmitted); err != nil {
		return err
	}
	if err := session.pollContext(); err != nil {
		return err
	}
	session.state.NativeSourceTurn = candidate.NativeSourceTurn
	return nil
}

func (session *nativeSourceResolutionSession) completeReadiness() error {
	candidate := *session.state
	if err := advanceNativeSourceReadiness(&candidate, session.actor); err != nil {
		return err
	}
	if err := session.pollContext(); err != nil {
		return err
	}
	session.state.NativeSourceTurn = candidate.NativeSourceTurn
	return nil
}

func (session *nativeSourceResolutionSession) readinessPolicy(input *closedDispatchAdmission) (*NativeParticipantProgressAdmission, bool, error) {
	if err := session.check(); err != nil {
		return nil, false, err
	}
	s := session.state
	scope, err := input.economicPolicyScope(session, NativeSourceCallbackBeginReadiness)
	if err != nil {
		return nil, false, err
	}
	if err := scope.validateReadiness(); err != nil {
		return nil, false, err
	}
	player, _ := playerByIDValue(*s, session.actor)
	if player.Controller == ControllerHuman {
		err := session.completeAdmittedEconomicCallback(NativeSourceCallbackBeginSliders)
		return nil, err == nil, err
	}
	if player.Controller != ControllerAI {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	// Even SAME-level proof needs actual native Level history, never a legacy
	// display fallback when the selected source compartment is missing.
	nation := nationForID(s, player.NationID)
	if session.runtime.NativeReadiness == nil || nation.NativeEconomy == nil || nation.NativeEconomy.Readiness == nil {
		return nil, false, nil
	}
	admitted, err := session.requestEconomicPolicy(scope.ref)
	if err != nil {
		return nil, false, err
	}
	if err := session.pollContext(); err != nil {
		return nil, false, err
	}
	switch admitted.disposition {
	case NativeParticipantPolicyKnownNone:
		if admitted.lockedIntent {
			err := session.completeAdmittedEconomicCallback(NativeSourceCallbackBeginSliders)
			return nil, err == nil, err
		}
		err := session.completeReadiness()
		return nil, err == nil, err
	case NativeParticipantPolicyProposeBody:
		if admitted.proposal == nil || admitted.proposal.Type != CommandSetReadiness || admitted.bodyPhase != NativeParticipantPhaseMap {
			return nil, false, fmt.Errorf("source readiness requires its actual ordinary body")
		}
		// Changed SetLevel ALWAYS calls source RecalcCost. Do not authorize
		// only its HP prefix when material coefficients/history are missing.
		if !nativeMaterialEnabled(session.runtime) || nation.NativeEconomy.Readiness.Material == nil {
			return nil, false, nil
		}
		return admitted, false, nil
	case NativeParticipantPolicyUnavailable:
		return nil, false, nil
	default:
		return nil, false, fmt.Errorf("invalid source readiness disposition")
	}
}

// Post-body continuation can finish NO-EFFECT readiness but must stop before a
// proposed NEXT body. It probes the SAME locked actual snapshot read-only; a
// new command/work proposal is neither applied nor published with research.
func (session *nativeSourceResolutionSession) tryCompleteReadiness() (bool, error) {
	probe := *session
	probe.command = nil
	probe.purpose = nativeParticipantReadPlan
	_, complete, err := probe.readinessPolicy(nil)
	return complete, err
}
