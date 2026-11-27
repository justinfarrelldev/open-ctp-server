package engine

import (
	"context"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func finalizeNativeSourceActorEnd(state State, command Command, sources Sources) (State, []Event, Result, error) {
	if state.Terminal.Ended {
		return finalizeApply(state, command, EventTerminal, terminalPayload(&state), nil, sources)
	}
	return finalizeApply(state, command, EventNativeActorEnded, canonicalPayload(command.Payload), nil, sources)
}

func (s *nativeSourceResolutionSession) finishNativeSourceScoreEnd(ref NativeSourceCallbackReference) error {
	if !s.state.Terminal.Ended || s.state.Terminal.Reason != sourceCalendarVictory {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackStartNewYear, s.actor); err != nil {
		return err
	}
	return s.finishNativeSourceTerminalEnd()
}

func (s *nativeSourceResolutionSession) finishNativeSourceConquestEnd(ref NativeSourceCallbackReference) error {
	if !s.state.Terminal.Ended || s.state.Terminal.Reason != sourceConquestVictory {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackRemoveDeadPlayers, s.actor); err != nil {
		return err
	}
	return s.finishNativeSourceTerminalEnd()
}

func (s *nativeSourceResolutionSession) finishNativeSourceTerminalEnd() error {
	if err := s.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err := s.drainNativeAnnualBarbarianArmies(); err != nil {
		return err
	}
	return s.finishNativeSourceTerminalCityWork()
}

func (s *nativeSourceResolutionSession) finishNativeSourceTerminalCityWork() error {
	// Finish already-enqueued CityData::EndTurn work, but do not queue the next
	// Begin or run WorldBegin. Do not publish an unconsumed event as completed.
	for queue := s.state.NativeSourceTurn.Events.Queue; len(queue) != 0; queue = s.state.NativeSourceTurn.Events.Queue {
		if queue[0].Kind != NativeSourceEventBuyFront {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := beginNativeSourceEvent(s.state); err != nil {
			return err
		}
		if err := s.runBuyFrontEvent(); err != nil {
			return err
		}
	}
	attachAIWork(s.state, Command{}) // The shared canonical cleanup before trial validation.
	return nil
}

func validateNativeSourceScoreState(state State, runtime *rules.RuntimeRules) error {
	read := participantValidationRead{state: &state, runtime: runtime}
	return read.validateNativeSourceScoreState()
}

func (read *participantValidationRead) validateNativeSourceScoreState() error {
	state, runtime := *read.state, read.runtime
	source := runtime != nil && runtime.NativeSourceEventsVersion == rules.NativeSourceEventsVersion
	for _, n := range state.Nations {
		if !source && nativePlayerDeath(&n) != nil {
			return ErrNativeSourceFrameUnavailable
		}
		if n.NativeScoreHistory == nil {
			continue
		}
		if !source || n.NativeParticipant == nil || n.NativeScoreHistory.Feats < 0 || n.NativeScoreHistory.CitiesRecaptured < 0 {
			return ErrNativeSourceFrameUnavailable
		}
		if d := runtime.DifficultyEffects(); d == nil || d.Score == nil {
			return ErrNativeSourceFrameUnavailable
		}
	}
	if !source {
		return nil
	}
	if state.Terminal.Ended {
		if state.Policy.Deadline != nil || len(state.Policy.Queue) != 0 || len(state.Policy.EarlyEnds) != 0 {
			return ErrNativeSourceFrameUnavailable
		}
		if h := state.NativeSourceTurn; h != nil && h.Scheduler != nil {
			for _, slot := range h.Scheduler.Slots {
				if len(slot.Goals) != 0 || len(slot.NewGoals) != 0 || slot.Work != nil {
					return ErrNativeSourceFrameUnavailable
				}
			}
		}
	}
	if err := read.validateNativePlayerDeaths(); err != nil {
		return err
	}
	if state.Terminal.Reason == sourceConquestVictory {
		return validateNativeSourceConquestTerminal(state, runtime)
	}
	if state.Terminal.Reason != sourceCalendarVictory {
		return nil
	}
	h := state.NativeSourceTurn
	p := state.Pollution
	if !state.Terminal.Ended || !state.Phase.ResolutionLocked || state.Phase.DeadlineID != "" || len(state.Deadlines) != 0 || h == nil || h.Stage != NativeSourceStageDispatch || h.Events == nil || h.Events.Current != nil || len(h.Events.Queue) != 0 || p == nil || p.Native == nil || p.Native.SourceEnd == nil || runtime.NativeTurnConstants == nil || runtime.NativeTurnConstants.NewYear == nil {
		return ErrNativeSourceFrameUnavailable
	}
	ref := *p.Native.SourceEnd
	if ref.FrameTurn != state.Phase.Turn || ref.Actor != h.Events.SelectedActor || ref.EventSerial >= h.Events.NextSerial || h.Generation <= ref.FrameGeneration {
		return ErrNativeSourceFrameUnavailable
	}
	if err := read.validateNativeSourceYearHistory(ref); err != nil {
		return err
	}
	// The annual receipt is the later callback of the same EndTurn event.
	// The terminal snapshot needs the actual old actor's PlayerEnd as well.
	ending := nationForID(&state, nationForPlayer(state, ref.EventActor))
	if ending == nil || ending.NativeEconomy == nil || ending.NativeEconomy.TurnFlags == nil {
		return ErrNativeSourceFrameUnavailable
	}
	flags := ending.NativeEconomy.TurnFlags
	last := flags.LastEnd
	if last == nil || last.EventSerial != ref.EventSerial || last.FrameTurn != ref.FrameTurn || last.FrameGeneration >= ref.FrameGeneration || !flags.IsTurnOver || flags.EndTurnSoon || flags.TerrainPollution {
		return ErrNativeSourceFrameUnavailable
	}
	if err := read.validateNativePlayerTurnFlags(ref.EventActor, flags); err != nil {
		return err
	}
	deadline := int64(runtime.NativeTurnConstants.NewYear.EndYear)
	year, known := nativeYearAtSourceRound(runtime.Calendar, ref.PlayerRound)
	if !known || year < deadline {
		return ErrNativeSourceFrameUnavailable
	}
	if ref.PlayerRound > 0 {
		previous, known := nativeYearAtSourceRound(runtime.Calendar, ref.PlayerRound-1)
		if !known || previous >= deadline {
			return ErrNativeSourceFrameUnavailable
		}
	}
	winner, err := nativeSourceScoreWinner(context.Background(), state, runtime)
	if err != nil || winner != state.Terminal.WinningPlayerID || state.Victory != (VictoryState{WinnerNationID: nationForPlayer(state, winner), Reason: sourceCalendarVictory}) {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// Only an actual terminal writer may cancel a live FIFO. Never increase
// Consumed for work the server will not execute, including a suspended event.
func cancelNativeTerminalFrontier(s *State) error {
	h := s.NativeSourceTurn
	if !s.Terminal.Ended || h == nil || h.Events == nil || h.Director == nil || h.Generation == math.MaxUint64 {
		return ErrNativeSourceFrameUnavailable
	}
	f := h.Events
	f.TerminalCancelled = uint64(len(f.Queue))
	if f.Current != nil {
		f.TerminalCancelled++
	}
	f.Queue, f.Current, f.Pause = []NativeSourceEvent{}, nil, ""
	f.Combat, f.Founding = nil, nil
	h.Generation++
	h.Stage, h.Actor = NativeSourceStageDispatch, f.SelectedActor
	h.EnteredRevision, h.EnteredSequence = s.Revision, s.EventSequence
	h.Director.Queue, h.Director.End, h.Director.Held = []NativeSourceBeginSchedulerAction{}, nil, nil
	if h.Director.GameActions != nil {
		*h.Director.GameActions = NativeSourceGameActions{}
	}
	attachAIWork(s, Command{})
	return nil
}
