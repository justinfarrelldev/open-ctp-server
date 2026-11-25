package engine

import (
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// NewTurnCount::StartNewYear246 is called AFTER selecting neutral0, BEFORE
// enqueuing its Begin. Neutral's retained round has not yet incremented. This
// path never delegates to the all-player annual simulator or invents BeginTurn
// pollution callbacks when that callback is disabled.
func (s *nativeSourceResolutionSession) startNativeSourceYear(ref NativeSourceCallbackReference) error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if err = trial.startNativeSourceYearInTrial(ref); err != nil {
		return err
	}
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func (s *nativeSourceResolutionSession) startNativeSourceYearInTrial(ref NativeSourceCallbackReference) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, NativeSourceCallbackStartNewYear, s.actor); err != nil {
		return err
	}
	p, known := playerByIDValue(*s.state, s.actor)
	if !known || p.NativeIndex == nil || *p.NativeIndex != 0 || ref.PlayerRound < 0 || int64(ref.PlayerRound)+1 != int64(s.state.Phase.Turn) || s.runtime.Risk == nil || s.state.RetailRNG == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	header := s.state.NativeSourceTurn
	if header.YearlyTriggersEmpty == nil || !*header.YearlyTriggersEmpty || s.runtime.NativeTurnConstants == nil || s.runtime.NativeTurnConstants.NewYear == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	calendar := s.runtime.Calendar
	year, known := calendar.YearAtTurn(int(ref.PlayerRound) + calendar.EpochTurn)
	bounds := s.runtime.NativeTurnConstants.NewYear
	if !known || year >= int64(bounds.EarlyWarningYear) || year >= int64(bounds.EndYear) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// A_star_heuristic::Update113 refreshes only derived movement-cost grids.
	// Server path searches prepare fresh costs from current world dependencies;
	// no native heuristic grid is persisted, reused or exposed as world authority.
	// TurnCount::GetRound delegates to NewTurnCount::GetCurrentRound288,
	// the SELECTED neutral player's retained round before its Begin increment.
	// Pre-first is a real early return; post-first misses consume exactly one
	// shared draw. Spawn HITs remain unavailable, never fabricated empty sites.
	rng, err := nativeSourceBarbarianYearMiss(ref.PlayerRound, *s.state.RetailRNG, s.runtime.Risk)
	if err != nil {
		return err
	}
	// RunYearlyTriggers iterates the genuinely retained empty legacy list,
	// followed by real Pollution::EndRound, not active GEV script handlers.
	if err := s.endNativeSourceWorldRound(ref); err != nil {
		return err
	}
	s.state.RetailRNG = &rng
	return nil
}

func (s *nativeSourceResolutionSession) endNativeSourceWorldRound(ref NativeSourceCallbackReference) error {
	world := s.state.Pollution
	if world == nil || world.Native == nil {
		return ErrNativeEconomyUnavailable
	}
	cache := world.Native
	if cache.EndTurn != s.state.Phase.Turn-1 || cache.BeginTurn > s.state.Phase.Turn || (!s.runtime.PollutionDisabled && cache.BeginTurn != s.state.Phase.Turn) || len(world.History) != 5 {
		return ErrNativeEconomyUnavailable
	}
	if cache.SourceEnd == nil && (ref.PlayerRound != 0 || s.state.Phase.Turn != 1 || cache.CreatedTurn != 1) {
		return ErrNativeSourceFrameUnavailable // only genuine constructor sentinel, never old missing annual history
	}
	if cache.SourceEnd != nil && int64(cache.SourceEnd.PlayerRound)+1 != int64(ref.PlayerRound) {
		return ErrNativeSourceFrameUnavailable
	}
	// Actual Pollution::EndRound418 runs EVEN when Pollution::BeginTurn returned
	// before writes. It cumulatively adds retained Player pollution to history0,
	// then shifts the history and recalculates the source regression trend.
	levels, err := nativeRetainedPlayerPollution(s.ctx, *s.state)
	if err != nil {
		return err
	}
	total := world.History[0] + levels
	if total < math.MinInt32 || total > math.MaxInt32 {
		return fmt.Errorf("source EndRound pollution overflow")
	}
	if err = s.ctx.Err(); err != nil {
		return err
	}
	next := cloneNativeWorldPollution(world)
	copy(next.History[1:], next.History[:4])
	next.History[0] = total
	next.Trend = rules.RetailPollutionTrend(next.History)
	next.Native.EndTurn = s.state.Phase.Turn
	next.Native.SourceEnd = &ref
	s.state.Pollution = next
	return nil
}

func validateNativeSourceWorldEndHistory(state State, ref NativeSourceCallbackReference, runtime *rules.RuntimeRules) error {
	if runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil || state.Pollution == nil || state.Pollution.Native == nil {
		return ErrNativeSourceFrameUnavailable
	}
	player, known := playerByIDValue(state, ref.Actor)
	cursor, err := nativeParticipantCursorFor(state, ref.Actor, runtime)
	if err != nil || !known || player.NativeIndex == nil || *player.NativeIndex != 0 || cursor == nil {
		return ErrNativeSourceFrameUnavailable
	}
	eventPlayer, eventKnown := playerByIDValue(state, ref.EventActor)
	program, err := runtime.NativeController.Program()
	if err != nil {
		return err
	}
	if !eventKnown || eventPlayer.NativeIndex == nil || *eventPlayer.NativeIndex <= 0 || ref.SubjectID != "" || ref.Version != rules.NativeSourceEventsVersion || ref.RulesHash != state.Rules.ContentHash || ref.ProgramHash != program.ContentHash() || ref.NativeIdentityHash != cursor.NativeIdentityHash || ref.FrameTurn != state.Pollution.Native.EndTurn || ref.FrameTurn < 1 || ref.FrameTurn > state.Phase.Turn || ref.PlayerRound < 0 || int64(ref.PlayerRound)+1 != int64(ref.FrameTurn) || ref.FrameGeneration == 0 || ref.FrameGeneration > state.NativeSourceTurn.Generation || ref.FrameStage != NativeSourceStageCallback || ref.EventSerial == 0 || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.EventKind != NativeSourceEventEndTurn || ref.Callback != NativeSourceCallbackStartNewYear || ref.CallbackOrdinal != 3 || ref.MatchCycle != 0 || ref.ParticipantInvocation > cursor.Invocation {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
