package engine

import (
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NewNativeParticipantCallbackAdmission admits a semantically reexecuted body,
// NEVER callback completion. Only the original engine request carries provenance;
// public callback references, hashes and private-work bytes cannot mint it.
func NewNativeParticipantCallbackAdmission(request NativeParticipantProgressRequest) (*NativeParticipantProgressAdmission, error) {
	if request.origin == nil {
		return nil, fmt.Errorf("native callback body requires actual locked engine request")
	}
	origin := request.origin
	request.origin = nil
	if !reflect.DeepEqual(request, origin.scope) {
		return nil, fmt.Errorf("native callback source factory changed the actual request")
	}
	if err := validateNativeParticipantCallbackScope(origin.state, request); err != nil {
		return nil, err
	}
	return &NativeParticipantProgressAdmission{origin: origin, bodyPhase: request.Cursor.Phase, callbackBody: true}, nil
}

func validateNativeParticipantCallbackScope(state State, request NativeParticipantProgressRequest) error {
	if err := validateNativeParticipantCallbackWork(state, request); err != nil {
		return err
	}
	return ValidateNativeSourceCallbackReference(state, *request.SourceCallback, request.SourceCallback.Callback, request.Cursor.PlayerID)
}

func validateNativeParticipantCallbackWork(state State, request NativeParticipantProgressRequest) error {
	if state.NativeSourcePreflight || request.SourceCallback == nil || request.Command.AI == nil || request.ProposedWork == nil || request.Cursor.Pending != nil || request.Cursor.Turn != request.Turn || request.Command.ActorPlayerID != request.Cursor.PlayerID || request.ProposedWork.PlayerID != request.Cursor.PlayerID || !reflect.DeepEqual(&request.Command.AI.Next, request.ProposedWork) {
		return ErrNativeSourceFrameUnavailable
	}
	if state.AIControl == nil || state.AIControl.GameID != request.GameID || state.AIControl.RulesHash != request.RulesHash || state.AIControl.CatalogHash != request.CatalogHash || state.Rules.ContentHash != request.RulesHash || state.Revision != request.Revision || state.EventSequence != request.Sequence || state.Phase.Turn != request.Turn {
		return fmt.Errorf("native callback lost original actor/pins/frontier")
	}
	runtime, err := readOnlyRuntimeForState(state)
	if err != nil {
		return err
	}
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, request.Cursor.PlayerID, runtime)
	if err != nil || !reflect.DeepEqual(cursor, &request.Cursor) {
		return ErrNativeSourceFrameUnavailable
	}
	old, present := findAIPlayerWork(state.AIControl, request.Cursor.PlayerID)
	if present != (request.OldWork != nil) || present && !reflect.DeepEqual(&old, request.OldWork) {
		return fmt.Errorf("native callback lost original work root")
	}
	return validateAIWorkTransition(state, request.Command)
}

// The ordinary body really returned to the suspended source handler. This does
// not execute its next handler, consume a goal, or treat random FAIL as success.
func resumeNativeParticipantCallback(state *State, admitted *NativeParticipantProgressAdmission) error {
	scope := admitted.origin.scope
	if scope.SourceCallback == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.NativeSourceTurn.Events.Current == nil {
		return ErrNativeSourceFrameUnavailable
	}
	p := state.NativeSourceTurn.Events
	current := p.Current
	ref := scope.SourceCallback
	if current.Serial != ref.EventSerial || current.Kind != ref.EventKind || current.Callback != ref.Callback || current.CallbackOrdinal != ref.CallbackOrdinal || current.CallbackFrameGeneration != ref.FrameGeneration || p.SelectedActor != ref.Actor || p.Pause == NativeSourcePauseAwaitOutcome {
		return ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if err := enterNativeSourceFrame(state, NativeSourceStageCallback, ref.Actor, runtime); err != nil {
		return err
	}
	state.NativeSourceTurn.Events = cloneNativeSourceEvents(state.NativeSourceTurn.Events)
	state.NativeSourceTurn.Events.Current.CallbackFrameGeneration = state.NativeSourceTurn.Generation
	return nil
}
