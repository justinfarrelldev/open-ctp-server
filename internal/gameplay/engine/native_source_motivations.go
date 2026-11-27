package engine

import (
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func validateNativeMotivationEvaluation(state State, row NativeDiplomaticParticipant, runtime *rules.RuntimeRules, cursor *NativeParticipantCursor) error {
	caches := row.BeginCaches
	e := caches.MotivationEvaluation
	if e == nil {
		return nil
	}
	if caches.LastReset == nil || e.Unavailable == nil || caches.Motivations == nil || len(e.Unavailable) > 10 || len(caches.Motivations) > 10 {
		return fmt.Errorf("invalid source motivation evaluation")
	}
	expectedExclusions, err := diplomacy.MotivationPolicyExclusions(runtime.NativeFairMotivationsVersion)
	if err != nil || e.PolicyVersion != runtime.NativeFairMotivationsVersion || !reflect.DeepEqual(e.Exclusions, expectedExclusions) {
		return fmt.Errorf("unbound source motivation fairness policy")
	}
	ref := e.Callback
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if !known || ordinal != ref.CallbackOrdinal || ref.Callback != NativeSourceCallbackDiplomatMotivations || ref.EventKind != NativeSourceEventComputeMotivations || ref.Version != rules.NativeSourceEventsVersion || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.RulesHash != state.Rules.ContentHash || ref.NativeIdentityHash != row.NativeIdentityHash || ref.ProgramHash != state.NativeDiplomacy.CatalogHash || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 {
		return fmt.Errorf("unbound source motivation callback")
	}
	reset := caches.LastReset
	if ref.PlayerRound != reset.PlayerRound || ref.ParticipantInvocation != reset.ParticipantInvocation || ref.FrameTurn != reset.FrameTurn || ref.PlayerRound < 1 || ref.PlayerRound > *cursor.SourceRound || ref.FrameTurn > state.Phase.Turn || ref.EventSerial <= reset.EventSerial || ref.EventSerial >= state.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration <= reset.FrameGeneration || ref.FrameGeneration > state.NativeSourceTurn.Generation {
		return fmt.Errorf("rebound source motivation frontier")
	}
	kinds := map[diplomacy.DiplomaticMotivationKind]bool{}
	valid := func(k diplomacy.DiplomaticMotivationKind) bool {
		if e.PolicyVersion != "" && k == diplomacy.MotivationFearTradeRank {
			return false
		}
		switch k {
		case diplomacy.MotivationFearCityDefense, diplomacy.MotivationDesireGold, diplomacy.MotivationDesireMakeFriend, diplomacy.MotivationFearPiracy, diplomacy.MotivationDesireEnlistFriend, diplomacy.MotivationDesireAttack, diplomacy.MotivationFearScienceRank, diplomacy.MotivationFearMilitaryRank, diplomacy.MotivationFearTradeRank, diplomacy.MotivationFearPollution:
			return true
		}
		return false
	}
	for i, m := range caches.Motivations {
		if !valid(m.Kind) || kinds[m.Kind] || m.Priority < math.MinInt32 || m.Priority > math.MaxInt32 || i > 0 && caches.Motivations[i-1].Priority > m.Priority {
			return fmt.Errorf("invalid source motivation order/kind")
		}
		if (m.Kind == diplomacy.MotivationDesireGold) != (m.Gold != nil) || m.Gold != nil && (*m.Gold < math.MinInt32 || *m.Gold > math.MaxInt32) || (m.Kind == diplomacy.MotivationFearCityDefense) != (m.CityID != nil) || m.CityID != nil && (*m.CityID == "" || len(*m.CityID) > 512) {
			return fmt.Errorf("invalid source motivation argument")
		}
		kinds[m.Kind] = true
	}
	for _, k := range e.Unavailable {
		if !valid(k) || kinds[k] {
			return fmt.Errorf("invalid unavailable source motivation family")
		}
		kinds[k] = true
	}
	return nil
}

// The pure source kernel executes all eight PRE families in actual reverse
// registration order and PRIMARY stable sorting (AI-062). These hooks only
// read the same input caches and append motivations; no source hook writes an
// input, draws RNG or queues anything before PRIMARY. With script hooks excluded
// the event can be prepared atomically, then its genuine callback cursor walked
// to PRIMARY. Unknown authorized intelligence is retained as unknown, never
// converted into global foreign census/ranks or permission to propose.
func (s *nativeSourceResolutionSession) runMotivationsWithStrategy(uninterrupted bool, read callbackInputRead) error {
	return s.runMotivationTrial(uninterrupted, read, nil)
}

func (s *nativeSourceResolutionSession) runMotivationTrial(uninterrupted bool, read callbackInputRead, fork *phasePolicyFork) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing || (s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil) || !nativeSourcePlayerScriptsExclude(s.runtime, "ComputeMotivations") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if _, err := read.reference(s, NativeSourceCallbackMotivationFearPollution); err != nil {
		return err
	}
	// Strategic continuation detaches its own nation header and cursor before
	// writing. The initial event writes only Diplomacy and the turn frontier.
	trial := s.closedDiplomatTrial(actorDiplomacy, fork)
	var guard *guardedWorld
	if trial == nil {
		before, err := captureGuardedWorld(*s.state, s.runtime)
		if err != nil {
			return err
		}
		guard = &before
		trial, err = s.cloneTrialWith(fork)
		if err != nil {
			return err
		}
	}
	if err := s.applyMotivations(trial); err != nil {
		return err
	}
	var strategyErr error
	p := trial.state.NativeSourceTurn.Events
	if uninterrupted && trial.canContinueCallbackRun() && p.Current == nil && len(p.Queue) > 0 && p.Queue[0].Kind == NativeSourceEventNextStrategicState {
		strategyErr = trial.continueStrategicSelection()
	}
	if err := s.check(); err != nil {
		return err
	}
	if guard != nil {
		same, err := guard.matches(*s.state, s.runtime)
		if err != nil {
			return err
		}
		if !same {
			return ErrNativeSourceFrameUnavailable
		}
	}
	*s.state = *trial.state
	return strategyErr
}

func (s *nativeSourceResolutionSession) applyMotivations(trial *nativeSourceResolutionSession) error {
	facts, err := nativeSourceOwnMotivationFacts(s.ctx, *trial.state, s.actor, s.runtime, schedulerNeedsCheck)
	if err != nil {
		return err
	}
	// The public environmental producer must actually be bound. Nil foreign ranks
	// mean unavailable intelligence; nil unjoined own/public readers do not.
	if facts.RoundsToDisaster == nil && !facts.PollutionDisasterInactive && s.runtime.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	cursor, err := nativeParticipantCursorFor(*trial.state, s.actor, s.runtime)
	if err != nil {
		return err
	}
	player, _ := playerByIDValue(*trial.state, s.actor)
	nation := nationForID(trial.state, player.NationID)
	program, err := s.runtime.NativeController.Program()
	if err != nil {
		return err
	}
	personality, known := program.Record("Personality", nation.NativeIdentity.PersonalityID)
	if !known {
		return ErrNativeSourceFrameUnavailable
	}
	has := func(key, value string) bool {
		for _, v := range personality.Record.Values(key) {
			if v == value {
				return true
			}
		}
		return false
	}
	traits := diplomacy.DiplomaticPersonality{Aggressive: has("Conquest", "Agressive"), Passive: has("Conquest", "Passive"), Evil: has("Alignment", "Evil"), Military: has("Discovery", "Military"), Diplomatic: has("Discovery", "Diplomatic"), Economic: has("Discovery", "Economic")}
	_, strategy, err := program.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
	if err != nil {
		return err
	}
	priorities, err := diplomacy.OriginalDiplomaticMotivationPriorities(strategy)
	if err != nil {
		return err
	}
	result, err := diplomacy.ComputeDiplomaticMotivationsWithPolicy(s.ctx, traits, priorities, facts, s.runtime.NativeFairMotivationsVersion)
	if err != nil {
		return err
	}
	row := nativeDiplomaticParticipantFor(trial.state, s.actor)
	if row == nil || row.BeginCaches == nil || row.BeginCaches.LastReset == nil || row.BeginCaches.MotivationEvaluation != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	// The kernel above did the real work of these exact PRE hooks and PRIMARY.
	// This advances only the private event cursor, not a caller-supplied clock.
	if err := s.advancePolicyCallbacks(trial,
		NativeSourceCallbackMotivationFearRank,
		NativeSourceCallbackMotivationPressAdvantage,
		NativeSourceCallbackMotivationEnlistFriends,
		NativeSourceCallbackMotivationStopPiracy,
		NativeSourceCallbackMotivationMakeFriend,
		NativeSourceCallbackMotivationDesireGold,
		NativeSourceCallbackMotivationThreatenedCity,
		NativeSourceCallbackDiplomatMotivations,
	); err != nil {
		return err
	}
	ref, err := trial.dispatchReference(NativeSourceCallbackDiplomatMotivations)
	if err != nil {
		return err
	}
	row.BeginCaches.Motivations = result.Motivations
	row.BeginCaches.MotivationEvaluation = &NativeMotivationEvaluation{PolicyVersion: result.PolicyVersion, Exclusions: result.Exclusions, Callback: ref, Unavailable: result.Unavailable}
	if err := trial.insertPrivateEvent(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventStartNegotiations, Actor: s.actor}); err != nil {
		return err
	}
	if err := trial.finishPrivateInsertedEvent(); err != nil {
		return err
	}
	if err := validateNativeDiplomaticParticipants(*trial.state); err != nil {
		return err
	}
	return nil
}
