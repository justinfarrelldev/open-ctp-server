package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Engine-only dispatcher entry for the actual queued BeginTurn. This performs
// TurnCntEvent.cpp's m_current_round assignment BEFORE Player.BeginTurn starts.
// It neither completes Player.BeginTurn nor runs/skips any later handler.
func beginNativeSourceEvent(state *State) error {
	if state == nil || state.NativeSourcePreflight || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	runtime, err := runtimeRulesForState(*state)
	if err != nil {
		return err
	}
	if runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativeSourceTurn(*state, runtime); err != nil {
		return err
	}
	p := state.NativeSourceTurn.Events
	if p.Current != nil || p.Pause != "" || len(p.Queue) == 0 {
		return ErrNativeSourceFrameUnavailable
	}
	event := p.Queue[0]
	if event.Kind != NativeSourceEventBeginTurn || event.Actor != p.SelectedActor || event.Turn != state.Phase.Turn {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cursor, err := nativeParticipantCursorFor(*state, event.Actor, runtime)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if *cursor.SourceRound == math.MaxInt32 || event.PlayerRound != *cursor.SourceRound+1 {
		return fmt.Errorf("source BeginTurn round is not actual old+1")
	}
	// Own only the changed header/cursor. No world clone/IDs/RNG or supplied
	// actor-clock proof is needed for this genuine source-pure transition.
	next := *state
	next.NativeSourceTurn = cloneNativeSourceTurn(state.NativeSourceTurn)
	next.Nations = append([]Nation(nil), state.Nations...)
	player, _ := playerByIDValue(next, event.Actor)
	nation := nationForID(&next, player.NationID)
	nation.NativeParticipant = cursor
	round := event.PlayerRound
	cursor.SourceRound = &round
	frontier := next.NativeSourceTurn.Events
	frontier.Queue = append([]NativeSourceEvent{}, frontier.Queue[1:]...)
	frontier.Current = &event
	if err := enterNativeSourceFrame(&next, NativeSourceStageCallback, event.Actor, runtime); err != nil {
		return err
	}
	event.Callback = NativeSourceCallbackPlayerBegin
	event.CallbackOrdinal = 0
	event.CallbackFrameGeneration = next.NativeSourceTurn.Generation
	if err := validateNativeSourceTurn(next, runtime); err != nil {
		return err
	}
	*state = next
	return nil
}
