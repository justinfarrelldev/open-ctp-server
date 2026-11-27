package engine

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// PlayerTurn.cpp46–282: these are global TAIL events, not inline country
// callbacks. Capturing their actual source-array subjects is part of entry;
// neither queue insertion nor a subsequent ordinary body completes these events.
func nativeSourcePlayerBeginTail(state State, actor string) ([]NativeSourceEvent, error) {
	cities, err := SourceActorCityRoster(state, actor)
	if err != nil {
		return nil, err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return nil, err
	}
	armies, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return nil, err
	}
	queue := []NativeSourceEvent{}
	add := func(kind NativeSourceEventKind, subject string) {
		queue = append(queue, NativeSourceEvent{Kind: kind, Actor: actor, SubjectID: subject, Turn: state.Phase.Turn})
	}
	for _, kind := range []NativeSourceEventKind{NativeSourceEventWormholeTurn, NativeSourceEventPlayerPatience, NativeSourceEventPeaceMovement, NativeSourceEventPollutionTurn, NativeSourceEventBeginAllCities} {
		add(kind, "")
	}
	for _, id := range cities {
		add(NativeSourceEventCityPreProduction, id)
	}
	add(NativeSourceEventBeginProduction, "")
	for _, id := range cities {
		add(NativeSourceEventCityBegin, id)
	}
	add(NativeSourceEventBeginSupport, "")
	add(NativeSourceEventBeginImprovements, "")
	// BeginTurnEnemyUnits enumerates actual political slots, then each other
	// participant's unit/city arrays. These ordinary vision events reveal nothing
	// to the chooser merely by existing in the private engine queue.
	players := append([]Player(nil), state.Players...)
	for _, p := range players {
		if p.NativeIndex == nil {
			return nil, ErrNativeSourceFrameUnavailable
		}
	}
	sort.Slice(players, func(i, j int) bool { return *players[i].NativeIndex < *players[j].NativeIndex })
	for _, p := range players {
		if p.ID == actor {
			continue
		}
		foreignUnits, err := SourceActorUnitRoster(state, p.ID)
		if err != nil {
			return nil, err
		}
		for _, id := range foreignUnits {
			add(NativeSourceEventUnitVision, id)
		}
		foreignCities, err := SourceActorCityRoster(state, p.ID)
		if err != nil {
			return nil, err
		}
		for _, id := range foreignCities {
			add(NativeSourceEventCityVision, id)
		}
	}
	for _, kind := range []NativeSourceEventKind{NativeSourceEventBeginAgreements, NativeSourceEventResetMovement, NativeSourceEventAttemptRevolt, NativeSourceEventBeginEndGame} {
		add(kind, "")
	}
	for _, id := range units {
		add(NativeSourceEventBeginUnit, id)
	}
	for n := len(armies) - 1; n >= 0; n-- {
		add(NativeSourceEventBeginArmy, armies[n])
	}
	add(NativeSourceEventBeginGovernment, "")
	add(NativeSourceEventFinishBegin, "")
	return queue, nil
}

// The owned trial publishes reset/gold/queued-tail together before its next
// genuine inline entry. Resume starts at that next entry, never clears twice.
func runNativeSourcePlayerBegin(session *nativeSourceResolutionSession, read callbackInputRead) error {
	session.observeTileReadScope()
	ctx, state, runtime := session.ctx, session.state, session.runtime
	if ctx == nil || state == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ref, err := read.reference(session, NativeSourceCallbackPlayerBegin)
	if err != nil {
		return err
	}
	if runtime.NativeDiplomaticParticipantVersion != rules.NativeDiplomaticParticipantVersion || runtime.NativeEconomy == nil || runtime.NativeEconomy.GoldStatsVersion != rules.NativeGoldStatsVersion {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	tail, err := nativeSourcePlayerBeginTail(*state, ref.Actor)
	if err != nil {
		return err
	}
	p := state.NativeSourceTurn.Events
	if len(tail) > MaxNativeSourceEvents-len(p.Queue) || uint64(len(tail)) > math.MaxUint64-p.NextSerial {
		return fmt.Errorf("native source tail capacity exhausted")
	}
	next := *state
	next.Nations = append([]Nation(nil), state.Nations...)
	next.NativeDiplomacy = cloneNativeDiplomacyState(state.NativeDiplomacy)
	next.NativeSourceTurn = cloneNativeSourceTurn(state.NativeSourceTurn)
	if err := beginNativePlayerTurnFlags(&next, ref); err != nil {
		return err
	}
	// Flags fully admitted this detached writer, including its normalized
	// diplomacy and scheduler. Only the four private Begin resets follow.
	check := playerBeginReferenceCheck(coldPlayerBeginReference)
	private := ctx == context.Background() && session.processing
	if private {
		check = checkPlayerBeginResetReference
	}
	if err := beginNativeMapUnitVisionAtCallback(ctx, &next, ref, check); err != nil {
		return err
	}
	if err := resetNativeDiplomaticPlayerRequests(ctx, &next, ref, check); err != nil {
		return err
	}
	if err := clearNativeEconomyPlayerGoldStats(ctx, &next, ref, check); err != nil {
		return err
	}
	if err := resetNativeSourceArmyBegin(ctx, &next, ref, check); err != nil {
		return err
	}
	queueSession := *session
	queueSession.state = &next
	// The same handler is processing throughout: one batch has identical
	// GLOBAL TAIL call order, without cloning the full frontier/scheduler once
	// per city/unit/army event. No intermediate serial or effects escape.
	clone := cloneNativeSourceTurn
	if private {
		// The first clone above already detached and writer-normalized every slot.
		clone = clonePrivateWriterSuccessor
	}
	if err := queueSession.insertBatchWithClone(nativeSourceTail, tail, clone); err != nil {
		return err
	}

	// Strengths::Calculate is still inline Player.BeginTurn, BEFORE CtpAi. This
	// entry cannot be treated as completion of that actual producer.
	if private {
		err = enterSourceCallbackAfterBeginWrites(&next, NativeSourceCallbackPlayerStrengths, ref)
	} else {
		err = enterNativeSourceCallback(&next, NativeSourceCallbackPlayerStrengths)
	}
	if err != nil {
		return err
	}
	pinnedPrivateRuntime := false
	if private {
		pinned, e := readOnlyRuntimeForState(next)
		pinnedPrivateRuntime = e == nil && rules.EqualRuntimeRules(runtime, pinned)
	}
	if pinnedPrivateRuntime {
		err = validateBeginParticipantWrites(next, runtime, ref)
	} else {
		err = validateNativeSourceTurn(next, runtime)
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	*state = next
	return nil
}
