package engine

import (
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeGaiaVictory = "science_gaia_controller"

func nativeGaiaCompletionRound(existing, round int32, catalog *rules.NativeWorldUnion) (int32, error) {
	if round < 1 || existing < -1 || catalog == nil {
		return -1, ErrNativeSourceFrameUnavailable
	}
	if existing >= 0 {
		return existing, nil
	}
	var duration int32 = -1
	for _, object := range catalog.Objects {
		if object.TurnsToActivate != nil {
			duration = max(duration, *object.TurnsToActivate)
		}
	}
	if duration < 0 || round > math.MaxInt32-duration {
		return -1, ErrNativeSourceTurnCallbacksUnavailable
	}
	return round + duration, nil
}

// CtpAi_ProcessMatches starts the clock after producing opportunity orders,
// not during the earlier (empty) BeginTurnEndGame callback.
func (s *nativeSourceResolutionSession) startNativeAIGaiaCountdown(ref NativeSourceCallbackReference) error {
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackMatchResources, s.actor); err != nil {
		return err
	}
	if s.runtime.Bloodlust || s.runtime.NetworkGame || isBarbarianPlayer(*s.state, s.actor) {
		return nil
	}
	ready, err := nativeGaiaCanStartCountdown(*s.state, s.actor, s.runtime)
	if err != nil || !ready {
		return err
	}
	if err := rules.ValidateNativeWorldUnion(s.runtime.NativeWorldUnion); err != nil {
		return err
	}
	nation := nationForID(s.state, nationForPlayer(*s.state, s.actor))
	current := nation.NativeEconomy.Gaia.CompletedTurn
	due, err := nativeGaiaCompletionRound(current, ref.PlayerRound, s.runtime.NativeWorldUnion)
	if err != nil || due == current {
		return err
	}
	storeNativeGaiaDeadline(nation, due)
	return nil
}

// The caller has already bound the actor's real nation and checked its cache.
func storeNativeGaiaDeadline(nation *Nation, due int32) {
	next := cloneNativeNationEconomy(nation.NativeEconomy)
	next.Gaia.CompletedTurn = due
	nation.NativeEconomy = next
}

// EndTurnPollution has already run. A changed prerequisite invalidates the
// clock; retain a future qualified deadline without publishing a terminal.
func finishNativePlayerGaia(state *State, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) error {
	n := nationForID(state, nationForPlayer(*state, ref.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.Gaia == nil {
		return ErrNativeSourceFrameUnavailable
	}
	due := n.NativeEconomy.Gaia.CompletedTurn
	if due == -1 {
		return nil
	}
	if due <= 0 || runtime.Bloodlust || runtime.NetworkGame || isBarbarianPlayer(*state, ref.Actor) {
		return ErrNativeSourceFrameUnavailable
	}
	ready, err := nativeGaiaCanStartCountdown(*state, ref.Actor, runtime)
	if err != nil {
		return err
	}
	if !ready {
		storeNativeGaiaDeadline(n, -1)
		return nil
	}
	if due <= ref.PlayerRound {
		state.Victory = VictoryState{WinnerNationID: n.ID, Reason: nativeGaiaVictory}
		setTerminal(state, ref.Actor, nativeGaiaVictory)
	}
	return nil
}

func (s *nativeSourceResolutionSession) finishNativeSourceGaiaEnd(ref NativeSourceCallbackReference) error {
	if !s.state.Terminal.Ended || s.state.Terminal.Reason != nativeGaiaVictory || s.state.Terminal.WinningPlayerID != ref.Actor {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackPlayerEnd, s.actor); err != nil {
		return err
	}
	if err := s.finishCurrentSourceEvent(); err != nil {
		return err
	}
	return s.finishNativeSourceTerminalCityWork()
}

func validateNativeSourceGaiaTerminal(state State, runtime *rules.RuntimeRules) error {
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || state.Terminal.Reason != nativeGaiaVictory {
		return nil
	}
	winner := state.Terminal.WinningPlayerID
	h := state.NativeSourceTurn
	n := nationForID(&state, nationForPlayer(state, winner))
	if !state.Terminal.Ended || !state.Phase.ResolutionLocked || state.Phase.DeadlineID != "" || len(state.Deadlines) != 0 || h == nil || h.Stage != NativeSourceStageDispatch || h.Events == nil || h.Events.Current != nil || len(h.Events.Queue) != 0 || h.Events.SelectedActor != winner || n == nil || n.NativeEconomy == nil || n.NativeEconomy.Gaia == nil || n.NativeEconomy.TurnFlags == nil || runtime.Bloodlust || runtime.NetworkGame || isBarbarianPlayer(state, winner) {
		return ErrNativeSourceFrameUnavailable
	}
	flags := n.NativeEconomy.TurnFlags
	last := flags.LastEnd
	due := n.NativeEconomy.Gaia.CompletedTurn
	if last == nil || last.FrameTurn != state.Phase.Turn || !flags.IsTurnOver || last.EventSerial >= h.Events.NextSerial || last.FrameGeneration >= h.Generation || due <= 0 || due > last.PlayerRound || state.Victory != (VictoryState{WinnerNationID: n.ID, Reason: nativeGaiaVictory}) {
		return ErrNativeSourceFrameUnavailable
	}
	if err := validateNativePlayerTurnFlags(state, winner, flags, runtime); err != nil {
		return err
	}
	ready, err := nativeGaiaCanStartCountdown(state, winner, runtime)
	if err != nil {
		return err
	}
	if !ready {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
