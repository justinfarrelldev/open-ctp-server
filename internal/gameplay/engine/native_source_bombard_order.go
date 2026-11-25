package engine

import (
	"encoding/json"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeSourceEventBombardOrder    NativeSourceEventKind    = "bombard-order"
	NativeSourceCallbackBombardOrder NativeSourceCallbackKind = "bombard-order-primary"
)

// Private ownership from the accepted ordinary command. None of this is an
// independently resumable order or an authority derived from a saved event.
type nativeSourceBombardOrder struct {
	ref    NativeSourceCallbackReference
	offer  nativeSourceBombardOffer
	serial uint64
	result json.RawMessage
}

func nativeSourceBombardProposal(state State, command Command, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) (*nativeSourceBombardOffer, error) {
	if err := ValidateNativeSourceCallbackReference(state, ref, NativeSourceCallbackMatchResources, command.ActorPlayerID); err != nil {
		return nil, err
	}
	offer, _, err := nativeSourceBombardOfferAtCallback(state, ref, runtime)
	if err != nil {
		return nil, err
	}
	if offer == nil || !isNativeSourceBombardSubmission(&command) || command.ID != NativeSourceBombardCommandID(ref) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	p, err := decodeNativeSourceBombardBody(command.Payload)
	if err != nil || p.UnitID != offer.UnitID || p.TargetTileID != offer.TargetTileID {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return offer, nil
}

func validateNativeSourceBombardAdmission(state State, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	a, s := sources.nativeParticipantProgress, sources.nativeSourceSession
	if a == nil || !a.callbackBody || a.bombardOffer == nil || a.origin == nil || a.origin.purpose != nativeParticipantExecute || a.origin.scope.SourceCallback == nil || a.disposition != NativeParticipantPolicyProposeBody || a.proposal == nil || !reflect.DeepEqual(*a.proposal, command) || s == nil || s.command == nil || !reflect.DeepEqual(*s.command, command) || s.purpose != nativeParticipantExecute {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeParticipantCallbackScope(state, a.origin.scope); err != nil {
		return err
	}
	offer, err := nativeSourceBombardProposal(state, command, *a.origin.scope.SourceCallback, runtime)
	if err != nil {
		return err
	}
	if *offer != *a.bombardOffer {
		return ErrNativeSourceFrameUnavailable
	}
	unit, known := unitByID(state, offer.UnitID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	return offer.requireLockedTarget(state, *unit, runtime)
}

func applyNativeSourceBombardment(state *State, command Command, sources Sources, runtime *rules.RuntimeRules) (string, json.RawMessage, error) {
	if err := validateNativeSourceBombardAdmission(*state, command, runtime, sources); err != nil {
		return "", nil, err
	}
	a := sources.nativeParticipantProgress
	bound := *sources.nativeSourceSession
	bound.state, bound.runtime, bound.sources = state, runtime, sources
	bound.bombardOrder = nativeSourceBombardOrder{ref: *a.origin.scope.SourceCallback, offer: *a.bombardOffer}
	admitted, err := bound.runInline()
	if err != nil {
		return "", nil, err
	}
	if admitted != nil || bound.bombardOrder.result == nil {
		return "", nil, ErrNativeSourceFrameUnavailable
	}
	return EventBombarded, bound.bombardOrder.result, nil
}

func (s *nativeSourceResolutionSession) queueNativeSourceBombardOrder(ref NativeSourceCallbackReference) error {
	order := &s.bombardOrder
	if s.command == nil || !s.processing || order.ref != ref || order.serial != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	offer, err := nativeSourceBombardProposal(*s.state, *s.command, ref, s.runtime)
	if err != nil {
		return err
	}
	if *offer != order.offer {
		return ErrNativeSourceFrameUnavailable
	}
	order.serial = s.state.NativeSourceTurn.Events.NextSerial
	return s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBombardOrder, Actor: s.actor, SubjectID: offer.ArmyID, TargetTileID: offer.TargetTileID})
}

func (s *nativeSourceResolutionSession) nativeSourceBombardOrderInputs(event NativeSourceEvent) error {
	order := s.bombardOrder
	ref := order.ref
	if s.purpose != nativeParticipantExecute || ref.Callback != NativeSourceCallbackMatchResources || ref.Actor != s.actor || s.command == nil || !isNativeSourceBombardSubmission(s.command) || s.command.ActorPlayerID != s.actor || s.command.ID != NativeSourceBombardCommandID(ref) || order.result != nil || event.Serial != order.serial || event.Serial <= ref.EventSerial || event.Actor != s.actor || event.SubjectID != order.offer.ArmyID || event.TargetTileID != order.offer.TargetTileID || event.Kind != NativeSourceEventBombardOrder || event.Turn != ref.FrameTurn || event.PlayerRound != ref.PlayerRound || (event.Callback != "" && event.Callback != NativeSourceCallbackBombardOrder) {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runNativeSourceBombardOrder() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	event := trial.state.NativeSourceTurn.Events.Current
	if !trial.processing || event == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := trial.nativeSourceBombardOrderInputs(*event); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, NativeSourceCallbackBombardOrder)
	if err != nil {
		return err
	}
	order := &trial.bombardOrder
	parent := order.ref
	if ref.SubjectID != order.offer.ArmyID || ref.FrameGeneration <= parent.FrameGeneration || ref.Version != parent.Version || ref.RulesHash != parent.RulesHash || ref.ProgramHash != parent.ProgramHash || ref.NativeIdentityHash != parent.NativeIdentityHash || ref.ParticipantInvocation != parent.ParticipantInvocation {
		return ErrNativeSourceFrameUnavailable
	}
	army, known := armyByID(trial.state, order.offer.ArmyID)
	unit, alive := unitByID(*trial.state, order.offer.UnitID)
	if !known || !alive || unit.OwnerID != s.actor || !nativeSingletonMember(*unit, army) || army.NativeBegin == nil || !nativeArmyOrdersKnownEmpty(*army) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := order.offer.requireLockedTarget(*trial.state, *unit, trial.runtime); err != nil {
		return err
	}
	// ArmyBombardOrderEvent adds UNIT_ORDER_BOMBARD. The selected owner's
	// ExecuteOrders immediately consumes that order on return from Bombard.
	army.NativeBegin.ExecutedThisTurn = true
	kind, payload, err := resolveBombard(trial.state, *trial.command, trial.sources, trial.runtime, true)
	if err != nil {
		return err
	}
	if kind != EventBombarded || payload == nil {
		return ErrNativeSourceFrameUnavailable
	}
	order.result = payload
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	s.bombardOrder = trial.bombardOrder
	return nil
}

func finishNativeSourceBombardBody(state State, a *NativeParticipantProgressAdmission, eventType string, runtime *rules.RuntimeRules) error {
	if a == nil || a.origin == nil || a.origin.scope.SourceCallback == nil || a.proposal == nil || a.bombardOffer == nil || eventType != EventBombarded {
		return ErrNativeSourceFrameUnavailable
	}
	actor, offer := a.proposal.ActorPlayerID, a.bombardOffer
	army, known := armyByID(&state, offer.ArmyID)
	unit, alive := unitByID(state, offer.UnitID)
	if !known || !alive || unit.OwnerID != actor || !nativeSingletonMember(*unit, army) || army.NativeBegin == nil || !army.NativeBegin.ExecutedThisTurn || !nativeArmyOrdersKnownEmpty(*army) || unit.FirstMove == nil || *unit.FirstMove || unit.ActionState == nil || unit.ActionState.UsedSpecial == nil || !*unit.ActionState.UsedSpecial {
		return ErrNativeSourceFrameUnavailable
	}
	if movement, err := CurrentUnitMovement(*unit); err != nil || movement != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	return finishNativeSourceOpportunityCloseout(state, actor, *a.origin.scope.SourceCallback, runtime)
}
