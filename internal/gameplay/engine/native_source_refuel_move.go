package engine

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const (
	NativeSourceEventFinishMove    NativeSourceEventKind    = "finish-move"
	NativeSourceCallbackFinishMove NativeSourceCallbackKind = "finish-move"
)

// Request-local MoveOrder and continuation. None of its intermediate states
// can be restored as motion authority or published as an unfinished command.
type nativeSourceRefuelMove struct {
	ref        NativeSourceCallbackReference
	offer      nativeSourceRefuelOffer
	nextSerial uint64
	step       int
	generation uint64
	complete   bool
}

// Rebind the payload to the same observation used to choose it. This is also
// used before submission, so canonical vetoes belong to requireLockedArrival.
func nativeSourceRefuelProposal(state State, command Command, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) (*nativeSourceRefuelOffer, error) {
	if err := ValidateNativeSourceCallbackReference(state, ref, NativeSourceCallbackMatchResources, command.ActorPlayerID); err != nil {
		return nil, err
	}
	offer, err := nativeSourceRefuelOfferAtCallback(state, ref, runtime)
	if err != nil {
		return nil, err
	}
	if offer == nil || command.Type != CommandMoveUnit || command.ID != NativeSourceRefuelCommandID(ref) || command.IdempotencyKey != command.ID {
		return nil, ErrNativeSourceFrameUnavailable
	}
	var p moveUnitPayload
	if err := decodePayload(command.Payload, &p); err != nil {
		return nil, err
	}
	if p.UnitID != offer.UnitID || len(p.Path) != 1 || p.Path[0] != offer.to || p.TargetX != nil || p.TargetY != nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	return offer, nil
}

func validateNativeSourceRefuelMoveAdmission(state State, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	a := sources.nativeParticipantProgress
	s := sources.nativeSourceSession
	if a == nil || !a.callbackBody || a.refuelOffer == nil || a.origin == nil || a.origin.purpose != nativeParticipantExecute || a.origin.scope.SourceCallback == nil || a.disposition != NativeParticipantPolicyProposeBody || a.proposal == nil || !reflect.DeepEqual(*a.proposal, command) || s == nil || s.command == nil || !reflect.DeepEqual(*s.command, command) || s.purpose != nativeParticipantExecute {
		return ErrNativeSourceFrameUnavailable
	}
	offer, err := nativeSourceRefuelProposal(state, command, *a.origin.scope.SourceCallback, runtime)
	if err != nil {
		return err
	}
	if *offer != *a.refuelOffer {
		return ErrNativeSourceFrameUnavailable
	}
	return offer.requireLockedArrival(state, command.ActorPlayerID, runtime)
}

func applyNativeSourceRefuelMove(state *State, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	if err := validateNativeSourceRefuelMoveAdmission(*state, command, runtime, sources); err != nil {
		return err
	}
	a := sources.nativeParticipantProgress
	bound := *sources.nativeSourceSession
	bound.state, bound.runtime, bound.sources = state, runtime, sources
	bound.refuelMove = nativeSourceRefuelMove{ref: *a.origin.scope.SourceCallback, offer: *a.refuelOffer}
	admitted, err := bound.runInline()
	if err != nil {
		return err
	}
	if admitted != nil || !bound.refuelMove.complete {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) queueNativeSourceRefuelMove(ref NativeSourceCallbackReference) error {
	move := &s.refuelMove
	if s.command == nil || !s.processing || move.ref != ref || move.nextSerial != 0 {
		return ErrNativeSourceFrameUnavailable
	}
	offer, err := nativeSourceRefuelProposal(*s.state, *s.command, ref, s.runtime)
	if err != nil {
		return err
	}
	if *offer != move.offer {
		return ErrNativeSourceFrameUnavailable
	}
	move.nextSerial, move.generation = s.state.NativeSourceTurn.Events.NextSerial, ref.FrameGeneration
	return s.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventMoveOrder, Actor: s.actor, SubjectID: move.offer.ArmyID})
}

var nativeSourceRefuelMoveEvents = [...]NativeSourceEventKind{NativeSourceEventMoveOrder, NativeSourceEventMoveArmy, NativeSourceEventFinishMove, NativeSourceEventMoveUnits, NativeSourceEventMoveUnits}
var nativeSourceRefuelMoveCallbacks = [...]NativeSourceCallbackKind{NativeSourceCallbackMoveOrder, NativeSourceCallbackMoveArmy, NativeSourceCallbackFinishMove, NativeSourceCallbackMoveUnits, NativeSourceCallbackCheckMoveOrders}

func (s *nativeSourceResolutionSession) nativeSourceRefuelMoveEventInputs(event NativeSourceEvent) error {
	move := s.refuelMove
	if move.ref.Callback != NativeSourceCallbackMatchResources || move.ref.Actor != s.actor || s.command == nil || s.command.Type != CommandMoveUnit || s.command.ActorPlayerID != s.actor || s.command.ID != NativeSourceRefuelCommandID(move.ref) || move.complete || move.step >= len(nativeSourceRefuelMoveEvents) || event.Serial != move.nextSerial || event.Serial <= move.ref.EventSerial || event.Actor != s.actor || event.SubjectID != move.offer.ArmyID || event.Kind != nativeSourceRefuelMoveEvents[move.step] {
		return ErrNativeSourceFrameUnavailable
	}
	if event.Callback != "" && event.Callback != nativeSourceRefuelMoveCallbacks[move.step] {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (s *nativeSourceResolutionSession) runNativeSourceRefuelMoveEvent() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	event := trial.state.NativeSourceTurn.Events.Current
	if !trial.processing || event == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := trial.nativeSourceRefuelMoveEventInputs(*event); err != nil {
		return err
	}
	move := &trial.refuelMove
	ref, err := CurrentNativeSourceCallbackReference(*trial.state, s.actor, nativeSourceRefuelMoveCallbacks[move.step])
	if err != nil {
		return err
	}
	if ref.FrameGeneration <= move.generation || ref.PlayerRound != move.ref.PlayerRound || ref.FrameTurn != move.ref.FrameTurn || ref.ParticipantInvocation != move.ref.ParticipantInvocation || ref.Version != move.ref.Version || ref.RulesHash != move.ref.RulesHash || ref.ProgramHash != move.ref.ProgramHash || ref.NativeIdentityHash != move.ref.NativeIdentityHash {
		return ErrNativeSourceFrameUnavailable
	}
	army, known := armyByID(trial.state, move.offer.ArmyID)
	unit, alive := unitByID(*trial.state, move.offer.UnitID)
	if !known || !alive || !nativeSingletonMember(*unit, army) || unit.OwnerID != s.actor || army.NativeBegin == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if ref.Callback != NativeSourceCallbackCheckMoveOrders && (unit.TypeID != move.offer.unitType || unit.TileID != move.offer.from || unit.Fuel != move.offer.fuel) {
		return ErrNativeSourceFrameUnavailable
	}
	switch ref.Callback {
	case NativeSourceCallbackMoveOrder:
		if !nativeArmyOrdersKnownEmpty(*army) {
			return ErrNativeSourceFrameUnavailable
		}
		// AddOrders executes immediately for the selected actor. A live
		// path is private to this body until CheckMoveOrders consumes it.
		army.NativeOrders = nil
		army.NativeBegin.ExecutedThisTurn = true
		move.nextSerial = trial.state.NativeSourceTurn.Events.NextSerial
		err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventMoveArmy, Actor: s.actor, SubjectID: army.ID})
	case NativeSourceCallbackMoveArmy:
		// The source's uncontested MoveArmy queues FinishMove, not MoveUnits.
		move.nextSerial = trial.state.NativeSourceTurn.Events.NextSerial
		err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventFinishMove, Actor: s.actor, SubjectID: army.ID})
	case NativeSourceCallbackFinishMove:
		if err := move.offer.requireLockedArrival(*trial.state, s.actor, trial.runtime); err != nil {
			return err
		}
		move.nextSerial = trial.state.NativeSourceTurn.Events.NextSerial
		err = trial.insert(nativeSourceAfterCurrent, NativeSourceEvent{Kind: NativeSourceEventMoveUnits, Actor: s.actor, SubjectID: army.ID})
	case NativeSourceCallbackMoveUnits:
		if err = moveUnitContext(trial.ctx, trial.state, s.actor, moveUnitPayload{UnitID: move.offer.UnitID, Path: []string{move.offer.to}}, trial.runtime); err == nil {
			err = enterNativeSourceCallback(trial.state, NativeSourceCallbackCheckMoveOrders)
		}
	case NativeSourceCallbackCheckMoveOrders:
		if err := move.offer.verifyArrival(*unit); err != nil {
			return err
		}
		army.NativeOrders = &NativeArmyOrders{Version: nativeArmyOrdersVersion, Empty: true}
		move.complete = true
	}
	if err != nil {
		return err
	}
	if ref.Callback != NativeSourceCallbackMoveUnits {
		if err := trial.finishCurrentSourceEvent(); err != nil {
			return err
		}
	}
	move.step++
	move.generation = ref.FrameGeneration
	if err := unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	s.refuelMove = trial.refuelMove
	return nil
}

func (offer nativeSourceRefuelOffer) requireLockedArrival(state State, actor string, runtime *rules.RuntimeRules) error {
	unit, known := unitByID(state, offer.UnitID)
	if !known || unit.OwnerID != actor {
		return ErrNativeSourceFrameUnavailable
	}
	locked, err := nativeSourceLockedRefuelArrival(state, actor, *unit, runtime)
	if err != nil {
		return err
	}
	if locked == nil || *locked != offer {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func (offer nativeSourceRefuelOffer) verifyArrival(unit Unit) error {
	movement, err := CurrentUnitMovement(unit)
	if err != nil {
		return err
	}
	if unit.ID != offer.UnitID || unit.ArmyID != offer.ArmyID || unit.TypeID != offer.unitType || unit.TileID != offer.to || unit.MaxFuel != offer.capacity || unit.Fuel != offer.capacity || movement != offer.movementAfter {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

func finishNativeSourceRefuelMoveBody(state State, a *NativeParticipantProgressAdmission, runtime *rules.RuntimeRules) error {
	if a == nil || a.origin == nil || a.origin.scope.SourceCallback == nil || a.proposal == nil || a.refuelOffer == nil {
		return ErrNativeSourceFrameUnavailable
	}
	actor := a.proposal.ActorPlayerID
	offer := a.refuelOffer
	army, known := armyByID(&state, offer.ArmyID)
	unit, alive := unitByID(state, offer.UnitID)
	if !known || !alive || !nativeSingletonMember(*unit, army) || unit.OwnerID != actor || !nativeArmyOrdersKnownEmpty(*army) || army.NativeBegin == nil || !army.NativeBegin.ExecutedThisTurn {
		return ErrNativeSourceFrameUnavailable
	}
	if err := offer.verifyArrival(*unit); err != nil {
		return err
	}
	return finishNativeSourceOpportunityCloseout(state, actor, *a.origin.scope.SourceCallback, runtime)
}

func finishNativeSourceOpportunityCloseout(state State, actor string, cause NativeSourceCallbackReference, runtime *rules.RuntimeRules) error {
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Director == nil || h.Director.GameActions == nil || len(h.Events.Queue) != 0 || h.Director.GameActions.Count != 0 || h.Director.GameActions.EndTurnRequested {
		return ErrNativeSourceFrameUnavailable
	}
	if current := h.Events.Current; current != nil {
		if current.Callback != NativeSourceCallbackPlayerEnd || h.Director.End == nil || h.Director.End.Cause != cause {
			return ErrNativeSourceFrameUnavailable
		}
		ref, err := CurrentNativeSourceCallbackReference(state, actor, current.Callback)
		if err != nil {
			return err
		}
		return nativeSourceDirectorEndBody(state, ref, runtime)
	}
	player, known := playerByIDValue(state, actor)
	if h.Stage != NativeSourceStageDispatch || h.Director.End != nil || !known || player.NativeIndex == nil || h.StopPlayer == nil || *h.StopPlayer != int32(*player.NativeIndex) {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
