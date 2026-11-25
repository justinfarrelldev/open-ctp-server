package engine

import (
	"encoding/json"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const EventGaiaCountdownStarted = "gaia.countdown_started"

type gaiaCountdownStarted struct {
	CompletedRound int32 `json:"completion_round"`
}

func nativeHumanGaiaDeadline(state State, actor string, r *rules.RuntimeRules) (int32, error) {
	if !nativeGaiaProfileEnabled(r) || r.Bloodlust || r.NetworkGame || state.NativeSourcePreflight || state.Terminal.Ended {
		return -1, ErrNativeSourceFrameUnavailable
	}
	// The source activation button writes on the current ordinary player's
	// turn. A queued order cannot choose a source round at submission time.
	if state.Phase.Mode != turns.ModeSequential && state.Phase.Mode != turns.ModeLongTurn {
		return -1, ErrPhaseRestricted
	}
	if state.Phase.ResolutionLocked || state.AsTurnPolicyState().ActivePlayer() != actor {
		return -1, ErrPhaseRestricted
	}
	player, known := playerByIDValue(state, actor)
	if !known || player.Controller != ControllerHuman || player.Lifecycle != PlayerActive || player.TakeoverPending || player.NativeIndex == nil || *player.NativeIndex <= 0 {
		return -1, ErrNativeSourceFrameUnavailable
	}
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.SelectedActor != actor || h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Events.Pause != "" {
		return -1, ErrNativeSourceFrameUnavailable
	}
	cursor, err := nativeParticipantCursorFor(state, actor, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return -1, ErrNativeSourceFrameUnavailable
	}
	ready, err := nativeGaiaCanStartCountdown(state, actor, r)
	if err != nil {
		return -1, err
	}
	if !ready || nationForID(&state, player.NationID).NativeEconomy.Gaia.CompletedTurn != -1 {
		return -1, ErrNativeSourceTurnCallbacksUnavailable
	}
	return nativeGaiaCompletionRound(-1, *cursor.SourceRound, r.NativeWorldUnion)
}

// The projection is advisory. A human activation rechecks the same conditions
// under the ordinary command lock; an offer never supplies a source clock.
func (i *Inspector) CanActivateGaia(actor string) bool {
	if i == nil {
		return false
	}
	_, err := nativeHumanGaiaDeadline(i.state, actor, i.runtime)
	return err == nil
}

func activateNativeHumanGaia(state *State, command Command, r *rules.RuntimeRules) (int32, error) {
	if command.Type != CommandActivateGaia || command.AI != nil {
		return -1, ErrNativeSourceFrameUnavailable
	}
	if err := decodePhysicalOrderObject(command.Payload, nil); err != nil {
		return -1, err
	}
	due, err := nativeHumanGaiaDeadline(*state, command.ActorPlayerID, r)
	if err != nil {
		return -1, err
	}
	storeNativeGaiaDeadline(nationForID(state, nationForPlayer(*state, command.ActorPlayerID)), due)
	return due, nil
}

func applyNativeGaiaActivation(state *State, command Command, r *rules.RuntimeRules) (string, json.RawMessage, error) {
	due, err := activateNativeHumanGaia(state, command, r)
	if err != nil {
		return "", nil, err
	}
	payload, err := json.Marshal(gaiaCountdownStarted{CompletedRound: due})
	return EventGaiaCountdownStarted, payload, err
}
