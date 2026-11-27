package engine

import (
	"fmt"
	"math"
)

func validateNativeSourceSliders(s State, actor string, kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	scope, err := openNativeSourceCallbackScope(&s, actor, kind)
	if err != nil {
		return scope.ref, err
	}
	return scope.ref, scope.validateSliders()
}

func (scope nativeSourceCallbackScope) validateSliders() error {
	s, ref := *scope.state, scope.ref
	if err := validateNativeDiplomaticParticipants(s); err != nil {
		return err
	}
	distance := uint64(4)
	if ref.Callback == NativeSourceCallbackSliderSearch {
		distance = 5
	} else if ref.Callback != NativeSourceCallbackBeginSliders {
		return ErrNativeSourceFrameUnavailable
	}
	row := nativeDiplomaticParticipantFor(&s, ref.Actor)
	if row == nil || row.WorldUnion == nil || row.WorldUnion.LastCheck == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.WorldUnion.LastCheck
	if prior.FrameTurn != ref.FrameTurn || prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration > math.MaxUint64-distance || prior.FrameGeneration+distance != ref.FrameGeneration {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	nation := nationForID(&s, nationForPlayer(s, ref.Actor))
	if nation == nil || nation.NativeParticipant == nil || nation.NativeParticipant.Phase != NativeParticipantPhaseMap || nation.NativeParticipant.Pending != nil {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func advanceNativeSourceSliders(s *State, actor string, kind NativeSourceCallbackKind) error {
	if _, err := validateNativeSourceSliders(*s, actor, kind); err != nil {
		return err
	}
	return enterSourceCallbackWithAdmission(s, nextSliderCallback(*s, actor, kind), frameAlreadyAdmitted)
}

func nextSliderCallback(s State, actor string, kind NativeSourceCallbackKind) NativeSourceCallbackKind {
	next := NativeSourceCallbackBeginTrade
	if kind == NativeSourceCallbackBeginSliders {
		p, _ := playerByIDValue(s, actor)
		if p.Controller == ControllerAI {
			next = NativeSourceCallbackSliderSearch
		}
	}
	return next
}
func (session *nativeSourceResolutionSession) completeSliders(kind NativeSourceCallbackKind) error {
	candidate := *session.state
	if err := advanceNativeSourceSliders(&candidate, session.actor, kind); err != nil {
		return err
	}
	if err := session.pollContext(); err != nil {
		return err
	}
	session.state.NativeSourceTurn = candidate.NativeSourceTurn
	return nil
}

func (session *nativeSourceResolutionSession) sliderPolicy(input *closedDispatchAdmission) (*NativeParticipantProgressAdmission, bool, error) {
	if err := session.check(); err != nil {
		return nil, false, err
	}
	s := session.state
	kind := s.NativeSourceTurn.Events.Current.Callback
	scope, err := input.economicPolicyScope(session, kind)
	if err != nil {
		return nil, false, err
	}
	if err := scope.validateSliders(); err != nil {
		return nil, false, err
	}
	player, _ := playerByIDValue(*s, session.actor)
	if player.Controller == ControllerHuman {
		if kind != NativeSourceCallbackBeginSliders {
			return nil, false, ErrNativeSourceFrameUnavailable
		}
		err := session.completeAdmittedEconomicCallback(nextSliderCallback(*s, session.actor, kind))
		return nil, err == nil, err
	}
	if player.Controller != ControllerAI {
		return nil, false, ErrNativeSourceFrameUnavailable
	}
	if !nativeSocialPolicySelected(session.runtime) {
		return nil, false, nil
	}
	cities, err := SourceActorCityRoster(*s, session.actor)
	if err != nil {
		return nil, false, err
	}
	// Literal default delta0 reset is not a heuristic choice. Only a proven
	// empty array AND identical actual levels makes SetSliders(true) no-effect.
	if kind == NativeSourceCallbackBeginSliders && len(cities) == 0 {
		n := nationForID(s, player.NationID)
		g, known := session.runtime.Government(n.GovernmentID)
		if !known || n.Workday == nil || n.Wages == nil || n.Rations == nil {
			return nil, false, nil
		}
		if *n.Workday == g.WorkdayExpectation && *n.Wages == g.WagesExpectation && *n.Rations == g.RationsExpectation {
			err := session.completeAdmittedEconomicCallback(nextSliderCallback(*s, session.actor, kind))
			return nil, err == nil, err
		}
	}
	admitted, err := session.requestEconomicPolicy(scope.ref)
	if err != nil {
		return nil, false, err
	}
	if err := session.pollContext(); err != nil {
		return nil, false, err
	}
	switch admitted.disposition {
	case NativeParticipantPolicyUnavailable:
		return nil, false, nil
	case NativeParticipantPolicyKnownNone:
		if len(cities) != 0 {
			return nil, false, fmt.Errorf("populated SetSliders must execute its derived refresh")
		}
		err := session.completeSliders(kind)
		return nil, err == nil, err
	case NativeParticipantPolicyProposeBody:
		if admitted.proposal == nil || admitted.proposal.Type != CommandSetSocialPolicy || admitted.bodyPhase != NativeParticipantPhaseMap {
			return nil, false, fmt.Errorf("source slider choice requires its ordinary shared body")
		}
		return admitted, false, nil
	default:
		return nil, false, ErrNativeSourceFrameUnavailable
	}
}

func finishNativeSourceSlidersContinuation(state *State, sources Sources) error {
	a := sources.nativeParticipantProgress
	if a == nil || !a.callbackBody || a.disposition != NativeParticipantPolicyProposeBody || a.origin == nil || a.origin.scope.SourceCallback == nil {
		return nil
	}
	old := *a.origin.scope.SourceCallback
	next := NativeSourceCallbackKind("")
	switch old.Callback {
	case NativeSourceCallbackBeginReadiness:
		next = NativeSourceCallbackBeginSliders
	case NativeSourceCallbackBeginSliders:
		next = NativeSourceCallbackSliderSearch
	case NativeSourceCallbackSliderSearch:
		next = NativeSourceCallbackBeginTrade
	default:
		return nil
	}
	current, err := CurrentNativeSourceCallbackReference(*state, old.Actor, next)
	if err != nil {
		return err
	}
	if a.origin.purpose != nativeParticipantExecute || sources.nativeSourceSession == nil || old.FrameGeneration == math.MaxUint64 || current.FrameGeneration != old.FrameGeneration+1 || current.EventSerial != old.EventSerial || current.EventActor != old.EventActor || current.EventKind != old.EventKind || current.PlayerRound != old.PlayerRound || current.ParticipantInvocation != old.ParticipantInvocation {
		return ErrNativeSourceFrameUnavailable
	}
	bound := *sources.nativeSourceSession
	if bound.processing || bound.actor != old.Actor || bound.purpose != nativeParticipantExecute {
		return ErrNativeSourceFrameUnavailable
	}
	bound.state = state
	bound.sources = sources
	_, err = bound.tryCompleteSliders()
	return err
}

func (session *nativeSourceResolutionSession) tryCompleteSliders() (bool, error) {
	probe := *session
	probe.command = nil
	probe.purpose = nativeParticipantReadPlan
	dispatch := openClosedDispatchAdmission(session.ctx, &probe)
	for {
		probe.dispatchAdmission = nil
		if probe.state.NativeSourceTurn.Events.Current == nil {
			return probe.state.NativeSourceTurn.Stage == NativeSourceStageDispatch, nil
		}
		kind := probe.state.NativeSourceTurn.Events.Current.Callback
		if dispatchWriterCallback(kind) {
			probe.dispatchAdmission = dispatch
		}
		if kind == NativeSourceCallbackBeginTrade {
			complete, err := probe.checkGoodsTrade()
			if err != nil || !complete {
				return false, err
			}
			continue
		}
		if kind == NativeSourceCallbackSettleTargets {
			complete, err := probe.checkSettleTargets()
			if err != nil || !complete {
				return false, err
			}
			continue
		}
		if kind == NativeSourceCallbackExploreTargets {
			complete, err := probe.checkExploreTargets()
			if err != nil || !complete {
				return false, err
			}
			continue
		}
		if kind == NativeSourceCallbackMiscTargets {
			complete, err := probe.checkMiscTargets()
			if err != nil || !complete {
				return false, err
			}
			continue
		}
		if kind == NativeSourceCallbackBeginSales {
			return probe.checkBeginSales()
		}
		if kind != NativeSourceCallbackBeginSliders && kind != NativeSourceCallbackSliderSearch {
			return true, nil
		}
		_, complete, err := probe.sliderPolicy(nil)
		if err != nil || !complete {
			return false, err
		}
	}
}
