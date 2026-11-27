package engine

import (
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeYearWarningText = "ID_END_OF_GAME_TIME_IS_RUNNING_OUT"

func nativeYearAtSourceRound(calendar rules.RuntimeCalendar, round int32) (int64, bool) {
	if round < 0 || calendar.EpochTurn > math.MaxInt-int(round) {
		return 0, false
	}
	return calendar.YearAtTurn(calendar.EpochTurn + int(round))
}

// RunNewYearMessages298 runs after EndRound, but before the neutral Begin is
// queued. GetCurrentYear reads neutral's retained, not incoming, round.
func (s *nativeSourceResolutionSession) runNativeSourceYearMessages(ref NativeSourceCallbackReference) error {
	year, known := nativeYearAtSourceRound(s.runtime.Calendar, ref.PlayerRound)
	bounds := s.runtime.NativeTurnConstants.NewYear
	if !known || s.state.Terminal.Ended {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if year >= int64(bounds.EarlyWarningYear) && s.state.NativeSourceTurn.YearWarning == nil {
		if err := s.sendNativeSourceYearWarning(ref); err != nil {
			return err
		}
	}
	if year >= int64(bounds.EndYear) {
		winner, err := nativeSourceScoreWinner(s.ctx, *s.state, s.runtime)
		if err != nil {
			return err
		}
		// Player::GameOver's out-of-time branches mark victory/defeat, not
		// death. Use the existing headless game-over authority and keep the roster.
		endGame(s.state, winner, sourceCalendarVictory)
	}
	return nil
}

func (s *nativeSourceResolutionSession) sendNativeSourceYearWarning(ref NativeSourceCallbackReference) error {
	if !nativeSourcePresentationMessagesMatch(s.runtime, map[string][]string{
		"73endofgametimeisrunningout": nativeSourceSLICTokens(`Text(ID_END_OF_GAME_TIME_IS_RUNNING_OUT);Show();MessageType("CIVILIZATION");`),
	}, true) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// SlicObject::Execute423 suppresses non-request robot messages in retail.
	// Headless uses owner notifications instead of client message windows.
	for _, p := range s.state.Players {
		if p.Lifecycle == PlayerActive && p.Controller == ControllerHuman {
			appendNotification(s.state, Notification{ID: "game-time-warning:" + p.ID, PlayerID: p.ID, Kind: "game.time_running_out", Turn: ref.FrameTurn, ContentID: nativeYearWarningText})
		}
	}
	s.state.NativeSourceTurn.YearWarning = &ref
	return nil
}

// The once flag outlives presentation retention. Only old states that have
// not executed a due warning may omit it; do not reconstruct one on reload.
func validateNativeSourceYearWarning(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceYearWarning()
}

func (read *participantValidationRead) validateNativeSourceYearWarning() error {
	state, runtime := *read.state, read.runtime
	warning := state.NativeSourceTurn.YearWarning
	if state.Pollution == nil || state.Pollution.Native == nil || state.Pollution.Native.SourceEnd == nil || runtime.NativeTurnConstants == nil || runtime.NativeTurnConstants.NewYear == nil {
		if warning != nil {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	end := *state.Pollution.Native.SourceEnd
	bounds := runtime.NativeTurnConstants.NewYear
	year, known := nativeYearAtSourceRound(runtime.Calendar, end.PlayerRound)
	if !known || year < int64(bounds.EarlyWarningYear) {
		if warning != nil {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	if warning == nil || year >= int64(bounds.EndYear) && (!state.Terminal.Ended || state.Terminal.Reason != sourceCalendarVictory) || warning.FrameTurn > end.FrameTurn {
		return ErrNativeSourceFrameUnavailable
	}
	if warning.FrameTurn == end.FrameTurn {
		if *warning != end {
			return ErrNativeSourceFrameUnavailable
		}
	} else if warning.FrameGeneration >= end.FrameGeneration || warning.EventSerial >= end.EventSerial {
		return ErrNativeSourceFrameUnavailable
	}
	if err := read.validateNativeSourceYearHistory(*warning); err != nil {
		return err
	}
	warnYear, known := nativeYearAtSourceRound(runtime.Calendar, warning.PlayerRound)
	if !known || warnYear < int64(bounds.EarlyWarningYear) {
		return ErrNativeSourceFrameUnavailable
	}
	if warning.PlayerRound > 0 {
		previous, known := nativeYearAtSourceRound(runtime.Calendar, warning.PlayerRound-1)
		if !known || previous >= int64(bounds.EarlyWarningYear) {
			return ErrNativeSourceFrameUnavailable
		}
	}
	return nil
}
