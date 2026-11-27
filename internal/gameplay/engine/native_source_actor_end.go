package engine

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine/turns"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const EventNativeActorEnded = "turn.actor_ended"

// The policy's accepted PASS provides an expected destination, not execution
// of Player::EndTurn or authority to select the next native actor.
func endNativeSourceActor(ctx context.Context, state *State, before, after turns.State, command Command, runtime *rules.RuntimeRules, sources Sources) error {
	if ctx == nil || state == nil || runtime == nil || runtime.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || command.Type != CommandPass || (after.Turn != before.Turn && after.Turn != before.Turn+1) || before.ActiveIndex == after.ActiveIndex || after.ActivePlayer() == "" {
		return fmt.Errorf("source actor end policy boundary: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	actor, nextActor := command.ActorPlayerID, after.ActivePlayer()
	switch before.Mode {
	case turns.ModeSequential, turns.ModeLongTurn:
	case turns.ModeHybrid:
		// Only a same-year human PASS joins here. The source End chain must
		// still independently select the phase destination.
		if before.Stage != turns.StageConflict || after.Stage != turns.StageConflict || before.Turn != after.Turn || before.ActivePlayer() != actor || len(after.Queue) != 0 || command.AI != nil {
			return fmt.Errorf("source actor end hybrid conflict boundary: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
		from, known := playerByIDValue(*state, actor)
		next, nextKnown := playerByIDValue(*state, nextActor)
		if !known || !nextKnown || from.Controller != ControllerHuman || next.Controller != ControllerHuman || from.TakeoverPending || next.TakeoverPending || from.NativeIndex == nil || next.NativeIndex == nil || *from.NativeIndex <= 0 || *next.NativeIndex <= *from.NativeIndex {
			return fmt.Errorf("source actor end hybrid conflict participants: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
		if before.ComponentIndex != after.ComponentIndex && (sources.nativeParticipantProgress != nil || !nativeSourceCrossComponentReady(*state, before, after, from, next)) {
			return fmt.Errorf("source actor end cross-component boundary: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
	default:
		return fmt.Errorf("source actor end policy mode: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	return runNativeSourceEndHandoff(ctx, state, actor, nextActor, after.Turn, runtime, sources)
}

func nativeSourceCrossComponentReady(state State, before, after turns.State, from, next Player) bool {
	if before.ComponentIndex < 0 || before.ComponentIndex >= len(before.Components) || after.ComponentIndex != before.ComponentIndex+1 || after.ComponentIndex >= len(after.Components) || len(after.EarlyEnds) != 0 || nativeSourceHasPendingOutcome(state) {
		return false
	}
	// Persisted membership is sorted by ID, not by native slot. Never read
	// its last/first position as evidence of completed or unvisited turns.
	for _, actor := range before.Components[before.ComponentIndex] {
		if actor == from.ID {
			continue
		}
		p, known := playerByIDValue(state, actor)
		if !known || p.NativeIndex == nil || *p.NativeIndex <= 0 || *p.NativeIndex >= *from.NativeIndex {
			return false
		}
		n := nationForID(&state, p.NationID)
		if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil {
			return false
		}
		flags := n.NativeEconomy.TurnFlags
		if !flags.IsTurnOver || flags.LastEnd == nil || flags.LastEnd.FrameTurn != before.Turn {
			return false
		}
	}
	for _, actor := range after.Components[after.ComponentIndex] {
		if actor == next.ID {
			continue
		}
		p, known := playerByIDValue(state, actor)
		if !known || p.NativeIndex == nil || *p.NativeIndex <= *next.NativeIndex {
			return false
		}
	}
	return true
}

// Execute the End chain only after the caller admits the selected actor's
// actual End request. The destination is checked against ChooseNextPlayer;
// it is never the source of actor selection or permission to advance a year.
func runNativeSourceEndHandoff(ctx context.Context, state *State, actor, nextActor string, turn int, runtime *rules.RuntimeRules, sources Sources) error {
	player, known := playerByIDValue(*state, actor)
	if !known || (player.Controller != ControllerHuman && player.Controller != ControllerAI) || player.NativeIndex == nil {
		return fmt.Errorf("source actor end controller selection: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	wrapping := turn != state.Phase.Turn
	if wrapping && *player.NativeIndex != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if !runtime.PollutionDisabled {
		forecast, err := nativeSourcePollutionForecast(*state, runtime)
		if err != nil {
			return err
		}
		if !forecast.Known || forecast.Rounds != nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		levels, err := nativeRetainedPlayerPollution(ctx, *state)
		if err != nil {
			return err
		}
		reduction, err := nativeWorldPollutionReduction(*state, runtime)
		if err != nil {
			return err
		}
		trigger := runtimePollutionTrigger(*state, runtime.PollutionTriggers)
		phase := state.Pollution.Phase
		level := state.Pollution.History[0] + levels - reduction
		if phase < 0 || phase >= len(trigger.TriggerLevels) || level < math.MinInt32 || level > math.MaxInt32 || reduction == 0 && level > trigger.TriggerLevels[phase] {
			return ErrNativeSourceTurnCallbacksUnavailable // positive disaster graph unjoined
		}
	}
	nextPlayer, known := playerByIDValue(*state, nextActor)
	if !known || nextPlayer.NativeIndex == nil || (*nextPlayer.NativeIndex <= *player.NativeIndex && *nextPlayer.NativeIndex != 0) {
		return ErrNativeSourceTurnCallbacksUnavailable // source-order selection unavailable
	}
	for _, p := range state.Players {
		if p.NativeIndex == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	fromDirector := player.Controller == ControllerAI
	header := state.NativeSourceTurn
	if header == nil || header.Events == nil || header.Events.SelectedActor != actor || len(header.Events.Queue) != 0 || header.Events.Pause != "" || header.Director == nil || header.Director.Held != nil || len(header.Director.Queue) != 0 || header.Director.GameActions == nil || header.Director.GameActions.Count != 0 || header.Director.GameActions.EndTurnRequested {
		return fmt.Errorf("source actor end frontier/pending actions: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	if fromDirector {
		admitted := sources.nativeParticipantProgress
		if admitted == nil || admitted.origin == nil || !admitted.callbackBody || admitted.origin.scope.SourceCallback == nil || admitted.origin.scope.Command.Type != CommandPass {
			return ErrNativeSourceFrameUnavailable
		}
		if err := nativeSourceDirectorEndBody(*state, *admitted.origin.scope.SourceCallback, runtime); err != nil {
			return fmt.Errorf("source End Director binding: %w", err)
		}
	} else if header.Events.Current != nil || header.Director.End != nil {
		return ErrNativeSourceFrameUnavailable
	}
	if !nativeSourceScriptsExcludeEvent(runtime, "EndTurn") {
		return fmt.Errorf("source actor end active scripts: %w", ErrNativeSourceTurnCallbacksUnavailable)
	}
	trial, err := canonicalClone(*state)
	if err != nil {
		return err
	}
	copyAIObservationTrace(&trial, *state)
	// Returning from the prior body is not a callback. The real end request
	// now inserts the ordinary EndTurn GEV at the already quiescent frontier.
	session := &nativeSourceResolutionSession{ctx: ctx, state: &trial, runtime: runtime, sources: sources, purpose: nativeParticipantExecute, actor: actor, processing: true, ownsEndHandoff: true}
	if !fromDirector {
		trial.NativeSourceTurn.Stage = NativeSourceStageDispatch
		trial.NativeSourceTurn.Actor = actor
		if err := session.insertPrivateEvent(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventEndTurn, Actor: actor}); err != nil {
			return err
		}
		if err := beginSourceEventWithClone(&trial, clonePrivateEventFrontier); err != nil {
			return err
		}
	}
	callbacks := []NativeSourceCallbackKind{NativeSourceCallbackPlayerEnd, NativeSourceCallbackRemoveDeadPlayers, NativeSourceCallbackChooseNextPlayer, NativeSourceCallbackStartNewYear, NativeSourceCallbackEnqueueBegin, NativeSourceCallbackWorldBegin}
	var ordinalStep *privateOrdinalStep
	if ctx == context.Background() {
		session.dispatchAdmission = openClosedDispatchAdmission(ctx, session)
		ordinalStep = &privateOrdinalStep{dispatch: session.dispatchAdmission}
	}
	for i, callback := range callbacks {
		if err := ctx.Err(); err != nil {
			return err
		}
		scope, err := ordinalStep.scope(&trial, trial.NativeSourceTurn.Events.SelectedActor, callback)
		if err != nil {
			return fmt.Errorf("source End %s reference: %w", callback, err)
		}
		ref := scope.ref
		switch callback {
		case NativeSourceCallbackPlayerEnd:
			if err := session.endNativeSourcePlayer(scope); err != nil {
				return fmt.Errorf("source Player.EndTurn: %w", err)
			}
			if fromDirector {
				trial.NativeSourceTurn.Director.End = nil
			}
			if trial.Terminal.Ended {
				if err := session.finishNativeSourceGaiaEnd(ref); err != nil {
					return fmt.Errorf("source Gaia terminal: %w", err)
				}
				if err := ValidateState(trial); err != nil {
					return err
				}
				*state = trial
				return nil
			}
		case NativeSourceCallbackRemoveDeadPlayers:
			nextActor, err = session.removeNativeSourceDeadPlayers(scope, nextActor)
			if err != nil {
				return fmt.Errorf("source RemoveDeadPlayers: %w", err)
			}
			if trial.Terminal.Ended {
				if err := session.finishNativeSourceConquestEnd(ref); err != nil {
					return fmt.Errorf("source conquest game over: %w", err)
				}
				if err := ValidateState(trial); err != nil {
					return err
				}
				*state = trial
				return nil
			}
			nextPlayer, known = playerByIDValue(trial, nextActor)
			if !known || nextPlayer.NativeIndex == nil || nextPlayer.Lifecycle != PlayerActive {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
		case NativeSourceCallbackChooseNextPlayer:
			players := make([]Player, 0, len(trial.Players))
			for _, p := range trial.Players {
				if p.Lifecycle == PlayerActive {
					players = append(players, p)
				}
			}
			sort.Slice(players, func(i, j int) bool { return *players[i].NativeIndex < *players[j].NativeIndex })
			chosen := ""
			for _, p := range players {
				if *p.NativeIndex > *player.NativeIndex {
					chosen = p.ID
					break
				}
			}
			if *player.NativeIndex == 0 {
				if !wrapping {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
				chosen = ""
				for _, p := range players {
					if *p.NativeIndex > 0 {
						chosen = p.ID
						break
					}
				}
			}
			if chosen == "" {
				for _, p := range players {
					if *p.NativeIndex == 0 {
						chosen = p.ID
						break
					}
				}
			}
			if chosen != nextActor {
				return ErrNativeSourceTurnCallbacksUnavailable
			}
			trial.NativeSourceTurn.Events.SelectedActor = chosen
			if trial.Policy.Stage == turns.StageSourceReplay {
				index := trial.Phase.ActivePlayerIndex + 1
				if index >= len(trial.Phase.ActivePlayerOrder) || trial.Phase.ActivePlayerOrder[index] != chosen {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
				trial.Phase.ActivePlayerIndex = index
			}
			session.actor = chosen
			// Headless server humans are externally controlled. Pause source
			// automation at the next external participant, independently of the
			// server's phase mode; do NOT invent DirectPlay client/host flags.
			if nextPlayer.Controller == ControllerHuman {
				stop := int32(*nextPlayer.NativeIndex)
				trial.NativeSourceTurn.StopPlayer = &stop
			}
		case NativeSourceCallbackStartNewYear:
			if *nextPlayer.NativeIndex == 0 {
				if err := session.startNativeSourceYear(ref); err != nil {
					return fmt.Errorf("source StartNewYear: %w", err)
				}
				if trial.Terminal.Ended {
					if err := session.finishNativeSourceScoreEnd(ref); err != nil {
						return fmt.Errorf("source score deadline: %w", err)
					}
					if err := ValidateState(trial); err != nil {
						return err
					}
					*state = trial
					return nil
				}
			}
		case NativeSourceCallbackEnqueueBegin:
			cursor, err := nativeParticipantCursorFor(trial, nextActor, runtime)
			if err != nil || cursor == nil || cursor.SourceRound == nil || *cursor.SourceRound == math.MaxInt32 {
				return ErrNativeSourceFrameUnavailable
			}
			if err := session.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventBeginTurn, Actor: nextActor, Turn: turn, PlayerRound: *cursor.SourceRound + 1}); err != nil {
				return err
			}
		case NativeSourceCallbackWorldBegin:
			// Disabled returns before writes. Otherwise execute the actual
			// global callback. The independently proved inactive forecast does
			// not create the original false-imminent UI warning (CTP-POLLUTION-001).
			if !runtime.PollutionDisabled {
				if err := session.runSourceWorldBegin(ref, turn); err != nil {
					return err
				}
			}
		}
		if callback != NativeSourceCallbackWorldBegin {
			if err := ordinalStep.enter(&trial, callbacks[i+1]); err != nil {
				return fmt.Errorf("source End entering %s: %w", callbacks[i+1], err)
			}
			if ordinalStep != nil {
				ordinalStep.prior, ordinalStep.written = ordinalStep.written, nil
			}
		}
	}
	if err := session.finishCurrentSourceEventAtTurn(turn); err != nil {
		return fmt.Errorf("source End completion at phase %d: %w", turn, err)
	}
	if err := session.drainNativeAnnualBarbarianArmies(); err != nil {
		return fmt.Errorf("source annual CreatedArmy: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateState(trial); err != nil {
		return err
	}
	*state = trial
	return nil
}

func (session *nativeSourceResolutionSession) endNativeSourcePlayer(scope nativeSourceCallbackScope) error {
	if !scope.isEndCallback(session, NativeSourceCallbackPlayerEnd) {
		return ErrNativeSourceFrameUnavailable
	}
	state, ref, ctx, runtime := session.state, scope.ref, session.ctx, session.runtime
	_, err := SourceActorCityRoster(*state, ref.Actor)
	if err != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, err := SourceActorUnitRoster(*state, ref.Actor); err != nil {
		return err
	}
	n := nationForID(state, nationForPlayer(*state, ref.Actor))
	if n == nil || n.NativeEconomy == nil || n.NativeEconomy.TurnFlags == nil || n.NativeEconomy.GoldStats == nil || n.NativeEconomy.Gaia == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	flags := cloneNativePlayerTurnFlags(n.NativeEconomy.TurnFlags)
	if flags.LastBegin == nil || flags.LastBegin.PlayerRound != ref.PlayerRound || flags.IsTurnOver {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// Gold::DeltaThisTurn is current level minus the actual retained baseline.
	// Refuse the active SLIC warning branch, not its unrelated negative guard.
	if n.Gold < 50 && int64(n.Gold)-int64(n.NativeEconomy.GoldStats.LevelLastTurn) < 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// Actual Player::EndTurn2665 writes these before any city/unit callbacks.
	// This receipt identifies the current entry, never certifies its outcome:
	// only the fully drained End event can be finalized and published.
	flags.IsTurnOver, flags.EndTurnSoon, flags.TerrainPollution = true, false, false
	flags.LastEnd = &ref
	n.NativeEconomy = cloneNativeNationEconomy(n.NativeEconomy)
	n.NativeEconomy.TurnFlags = flags
	// DiplomaticRequestPool::EndTurn187/210 recursively visits nodes but its
	// leaf is empty; msgExpired stays empty. No fabricated pool census is needed.
	// Actual EndTurnCity precedes units, including its source queue flags.
	if err := endNativeSourceCities(session, ref); err != nil {
		return err
	}
	// Unit.EndTurn uses the real source-order roster and exact heal/fuel kernel.
	if err := session.endHandoffUnits(ctx, state, ref.Actor, runtime); err != nil {
		return err
	}
	if err := EndNativeEconomyPlayerEcology(ctx, state, ref.Actor); err != nil {
		return err
	}
	return finishNativePlayerGaia(state, ref, runtime)
}

// Used immediately after opening the scope on the actor trial. The reference
// is data after this first write; later handlers must open their own scope.
func (scope nativeSourceCallbackScope) isEndCallback(s *nativeSourceResolutionSession, kind NativeSourceCallbackKind) bool {
	return scope.state == s.state && scope.ref.Actor == s.actor && scope.ref.EventKind == NativeSourceEventEndTurn && scope.ref.Callback == kind
}
