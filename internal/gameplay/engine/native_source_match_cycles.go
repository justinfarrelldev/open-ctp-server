package engine

import (
	"bytes"
	"context"
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Scheduler.cpp65 s_max_match_list_cycles6; CtpAi_ProcessMatches adds2 only
// for source highest difficulty ordinal5, not arbitrary catalog-last order.
func nativeSourceMatchingCycles(runtime *rules.RuntimeRules) (int32, error) {
	if runtime == nil || runtime.StartingAdvances == nil {
		return 0, ErrNativeSourceTurnCallbacksUnavailable
	}
	switch runtime.StartingAdvances.DifficultyID {
	case "impossible":
		return 8, nil
	case "beginner", "easy", "medium", "hard", "very-hard":
		return 6, nil
	}
	return 0, ErrNativeSourceTurnCallbacksUnavailable
}

// Called only in the read-only goal loop immediately after full scheduler
// admission. Its work validator has checked each ranked decision, including
// its actor reference and evidence. The matching pass additionally requires
// an evaluation (scheduler state alone permits a pending unevaluated goal).
func checkAdmittedMatchGoal(state State, actor string, runtime *rules.RuntimeRules, goal NativeSourceGoal, work *NativeSourceSchedulerWork) error {
	e := goal.Evaluation
	if !nativeSourceUnrankedGoal(goal) {
		switch {
		case e == nil || e.Explore == nil && e.Hut == nil && e.City == nil && e.Settlement == nil:
			return validateNativeSourceSettlementEvaluation(state, actor, goal, runtime)
		case e.Callback.Actor != actor:
			return ErrNativeSourceFrameUnavailable
		}
	}
	if e.Unavailable == "unjoined-city-map" && !nativeSourceCityEvaluationPrecedesCurrentAgents(e.Callback, work) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func matchingInputsWithAdmission(state State, actor string, runtime *rules.RuntimeRules, b *matchingPrefixAdmission) error {
	if err := b.participantInputs(state, actor, runtime); err != nil {
		return err
	}
	if err := b.scheduler(state, runtime); err != nil {
		return err
	}
	return admittedMatchRosterInputs(state, actor, runtime)
}

func nativeSourceMatchParticipantInputs(state State, actor string, runtime *rules.RuntimeRules) error {
	player, known := playerByIDValue(state, actor)
	if !known || (player.Controller != ControllerHuman && player.Controller != ControllerAI) || player.NativeIndex == nil || state.NativeSourceTurn == nil || state.NativeSourceTurn.Scheduler == nil || state.NativeSourceTurn.StopPlayer == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if player.Controller == ControllerAI {
		if err := nativeSourceClosedAINuclearInputs(state, actor, runtime); err != nil {
			return err
		}
		row := nativeDiplomaticParticipantFor(&state, actor)
		if row.Nuclear.LastConsideration == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		cities, err := SourceActorCityRoster(state, actor)
		if err != nil {
			return err
		}
		if len(cities) != 0 {
			if _, err := nativeSourceRushOffers(context.Background(), state, actor, runtime); err != nil {
				return err
			}
		}
		// The currently joined final opportunity path has zero city candidates.
		// Do not skip SpendGoldToRushBuy merely because the army list is empty.
		n := nationForID(&state, nationForPlayer(state, actor))
		if n == nil || n.NativeEconomy == nil || n.NativeEconomy.GoldStats == nil {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
		if err := validateNativeGoldStats(state, *n, runtime); err != nil {
			return err
		}
		if _, err := nativeGaiaCanStartCountdown(state, actor, runtime); err != nil {
			return fmt.Errorf("source opportunity Gaia inputs: %w", err)
		}
	}
	if !nativeSourcePlayerScriptsExclude(runtime, "ProcessMatches") {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

// Called only after the complete scheduler was admitted under runtime.
func admittedMatchRosterInputs(state State, actor string, runtime *rules.RuntimeRules) error {
	player, _ := playerByIDValue(state, actor)
	slot := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	if slot.Work == nil || slot.Work.LastGoalChanges == nil || slot.Work.MaxUndercommitted == nil || (len(slot.NewGoals) != 0 && !nativeSourceMatchingFounded(state, actor, slot.Work)) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, goal := range slot.Goals {
		if err := checkAdmittedMatchGoal(state, actor, runtime, goal, slot.Work); err != nil {
			return err
		}
	}
	armies, err := SourceActorArmyRoster(state, actor)
	if err != nil {
		return err
	}
	units, err := SourceActorUnitRoster(state, actor)
	if err != nil {
		return err
	}
	if len(armies) != 0 || len(units) != 0 {
		// Entry precedes the real Process_Squad_Changes PRIMARY. Retained dead
		// agents still belong to their old squads until that callback removes
		// them. Only validated actual deaths can explain a roster difference;
		// never synthesize removal from the current live army count.
		deaths, err := validateNativeSourceAgentDeaths(state, actor, slot.Work, runtime)
		if err != nil {
			return err
		}
		roster := nativeSourceMatchArmyRoster(state, actor, armies)
		work := slot.Work
		if birth := nativeSourceRuinFollowupBirth(work, work.Matching); birth != nil && len(work.NewSquads) == 1 && work.NewSquads[0].ID == birth.ArmyID {
			retained := *work
			retained.NewSquads = nil
			work = &retained
			roster = nativeSourceWithoutArmy(roster, birth.ArmyID)
		}
		if !nativeSourceSquadEntryRosterMatches(work, roster, deaths) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	}
	_, err = nativeSourceMatchingCycles(runtime)
	return err
}
func (s *nativeSourceResolutionSession) processMatchingSquads(b *matchingPrefixAdmission) error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	ref, err := s.matchCallbackWithAdmission(NativeSourceCallbackProcessSquadChanges, b)
	if err != nil {
		return err
	}
	// The caller already owns this trial and discards it on any error.
	if err := s.processSquadsAtCurrentCallback(ref); err != nil {
		return err
	}
	if err := b.enterMatchResources(s.state); err != nil {
		return err
	}
	return s.check()
}
func (s *nativeSourceResolutionSession) runUnrankedMatchingCycle() (*NativeParticipantProgressAdmission, error) {
	fork := s.ownedCallbackTrial
	// The ordinary final cycle updates idle armies, domestic rush/Gaia, and the
	// scheduler. Combat, bombard and refuel continuations have wider writes.
	if s.combat == nil && !s.strategicComplete && s.refuelMove.ref.Callback == "" && s.bombardOrder.ref.Callback == "" {
		const writes = actorArmies | actorCities | actorNations
		if trial := s.closedFinalMatchingProbe(writes); trial != nil {
			return s.finishMatchingProbe(trial)
		}
		fork = func() (*nativeSourceResolutionSession, func() error, error) {
			return s.actorCallbackTrial(writes)
		}
	}
	trial, unchanged, err := fork()
	if err != nil {
		return nil, err
	}
	offer, err := trial.runUnrankedMatchingCycleInTrial()
	if err != nil {
		return nil, err
	}
	if offer {
		return s.requestGuardedMatchingOffer(unchanged)
	}
	if err = unchanged(); err != nil {
		return nil, err
	}

	*s.state = *trial.state
	s.refuelMove = trial.refuelMove
	s.bombardOrder = trial.bombardOrder
	return nil, nil
}

// The ordinary last cycle may discover an offer, but only queues events while
// processing. Probe without caller sources; an offer still reopens the real
// root before the factory runs. Non-final cycles keep their original trial.
func (s *nativeSourceResolutionSession) closedFinalMatchingProbe(writes actorBranches) *nativeSourceResolutionSession {
	if !s.canUseActorSavepoint() || s.sources.actorWriter.tiles.escaped {
		return nil
	}
	cur := s.state.NativeSourceTurn.Events.Current
	cycles, err := nativeSourceMatchingCycles(s.runtime)
	if err != nil || cur == nil || cur.Kind != NativeSourceEventProcessMatches || cur.Callback != NativeSourceCallbackMatchResources || cur.Actor != s.actor || cur.MatchCycle != cycles-1 {
		return nil
	}
	return s.localRecordTrial(writes, nil)
}

// A probe is not a proposal: bind the factory to the actual callback root,
// then recheck that root and the proposed body's legality after it returns.
func (s *nativeSourceResolutionSession) requestGuardedMatchingOffer(unchanged func() error) (*NativeParticipantProgressAdmission, error) {
	if err := unchanged(); err != nil {
		return nil, err
	}
	admitted, err := requestNativeSourcePolicy(*s.state, s.actor, s.command, s.runtime, s.sources, s.purpose)
	if err != nil {
		return nil, err
	}
	if admitted == nil || admitted.disposition != NativeParticipantPolicyProposeBody || admitted.proposal == nil || admitted.origin == nil || admitted.origin.scope.SourceCallback == nil {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err = unchanged(); err != nil {
		return nil, err
	}
	ref := *admitted.origin.scope.SourceCallback
	if isStrategicOpportunitySubmission(admitted.proposal) {
		o, e := strategicOpportunityAtCallback(*s.state, ref, s.runtime)
		if e != nil {
			return nil, e
		}
		if o == nil || o.Kind != admitted.proposal.Type || !bytes.Equal(o.Payload(), admitted.proposal.Payload) || admitted.proposal.ID != NativeStrategicOpportunityCommandID(ref) {
			return nil, ErrNativeSourceFrameUnavailable
		}
		admitted.strategicOpportunity = o
		return admitted, nil
	}
	switch admitted.proposal.Type {
	case CommandBombard:
		admitted.bombardOffer, err = nativeSourceBombardProposal(*s.state, *admitted.proposal, ref, s.runtime)
	case CommandMoveUnit:
		admitted.refuelOffer, err = nativeSourceRefuelProposal(*s.state, *admitted.proposal, ref, s.runtime)
	default:
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	if err != nil {
		return nil, err
	}
	return admitted, nil
}

func (s *nativeSourceResolutionSession) runUnrankedMatchingCycleInTrial() (bool, error) {
	return s.runMatchingCycleWithBranches(nil, nil)
}
func (s *nativeSourceResolutionSession) runMatchingCycleWithBranches(branches *matchingCycleBranches, b *matchingPrefixAdmission) (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	if !s.processing {
		return false, ErrNativeSourceFrameUnavailable
	}
	ref, err := s.matchCallbackWithAdmission(NativeSourceCallbackMatchResources, b)
	if err != nil {
		return false, err
	}
	cycles, err := nativeSourceMatchingCycles(s.runtime)
	if err != nil {
		return false, err
	}
	if ref.MatchCycle < 0 || ref.MatchCycle >= cycles {
		return false, ErrNativeSourceFrameUnavailable
	}
	// Work only on the caller's private ownedCallbackTrial. On an offer it
	// discards the speculative state and binds policy to the unchanged root.
	player, _ := playerByIDValue(*s.state, s.actor)
	slot := &s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	moved := nativeSourceMovedCycles(s.actor, slot.Work, ref)
	clearOnly := nativeSourceClearOnlyCycles(*s.state, s.actor, slot.Work, ref)
	empty := slot.Work.Matching != nil && slot.Work.Matching.NoMatch && slot.Work.Matching.Callback == ref
	written := batchOwnsRound(slot.Work, ref) || empty || nativeSourceHumanMatchingCurrent(*s.state, s.actor, slot.Work, ref) || nativeSourceRetainedFoundingCurrent(*s.state, s.actor, slot.Work, ref)
	for _, goal := range slot.Goals {
		// A ranked target is not an empty allocation. Its positive producer
		// must route through actual bids/commit/task execution, never disappear
		// through this no-ranked-goal compatibility branch.
		if !nativeSourceUnrankedGoal(goal) && !clearOnly && !moved && !written && !(nativeSourceMatchingFounded(*s.state, s.actor, slot.Work) && slot.Work.TotalAgents == 0 && slot.Work.CommittedAgents == 0 && len(slot.Work.Squads) == 0 && len(slot.Work.NewSquads) == 0 && len(slot.Work.Matches) == 0) {
			return false, fmt.Errorf("ranked source MatchResources task execution: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
	}
	if moved {
		if err := s.replayNativeSourceMovedCycle(slot, ref); err != nil {
			return false, err
		}
	} else if !clearOnly && !written {
		// Actual source Match_Resources(isRobot): no plans/eligible ranked
		// goals means no commitments or undercommitted-goal release.
		allocation, err := retail.Allocate(s.ctx, retail.AllocationInput{Goals: []retail.AllocationGoal{}, Squads: slot.Work.Squads, Previous: slot.Work.Matches})
		if err != nil {
			return false, err
		}
		if len(allocation.Plans) != 0 || len(allocation.Committed) != 0 || allocation.Needed != (retail.Strength{}) {
			return false, ErrNativeSourceFrameUnavailable
		}
	} else if written {
		if p := slot.Work.Matching; p != nil && p.Batch != nil {
			sch, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, p, s.runtime)
			if err != nil {
				return false, err
			}
			if err := checkNativeSourceBatchExhaustion(p, ref, sch.Checkpoint()); err != nil {
				return false, err
			}
		}
		if err := validateNativeSourceMatchingWork(*s.state, s.actor, slot.Work, s.runtime); err != nil {
			return false, err
		}
	} else {
		// Scheduler::Match_Resources712 breaks BEFORE the first plan when
		// committed_agents >= total_agents. The sole actual commitment remains;
		// do not erase its ranked matches through an EMPTY-goal allocation.
		// Only classification has run since ClearOrders. Free_Undercommitted
		// sees the same goal/force/commitment inputs and the already-proven
		// no-release result (the selected DEFEND goal is incremental).
		schedule, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, slot.Work.Matching, s.runtime)
		if err != nil {
			return false, err
		}
		cp := schedule.Checkpoint()
		if !cp.Done || cp.Pending != nil || cp.Allocation.ReleasedGoalID != "" || cp.Allocation.HighestUndercommitted != retail.BadUtility {
			return false, ErrNativeSourceFrameUnavailable
		}
	}
	if ref.MatchCycle+1 < cycles {
		next := NativeSourceEvent{Kind: NativeSourceEventProcessMatches, Actor: s.actor, MatchCycle: ref.MatchCycle + 1}
		if err := s.insertBatchWithClone(nativeSourceTail, []NativeSourceEvent{next}, branches.writerTurn); err != nil {
			return false, err
		}
		var publish fifoHeaderPublisher
		if b != nil {
			publish = b.publish
		}
		if err := s.finishSourceEventCandidate(s.state.Phase.Turn, clonePrivateEventFrontier, publish); err != nil {
			return false, err
		}
		return false, s.check()
	}
	if ref.MatchCycle+1 == cycles {
		offer, err := nativeSourceRefuelOfferAtCallback(*s.state, ref, s.runtime)
		if err != nil {
			return false, err
		}
		if offer != nil && s.refuelMove.ref.Callback == "" {
			// Yield before any opportunity, rush, army execution or Director
			// write. The accepted ordinary body will re-enter this exact event.
			return true, nil
		}
		bombard, bombardChecked, err := nativeSourceBombardOfferAtCallback(*s.state, ref, s.runtime)
		if err != nil {
			return false, err
		}
		if bombard != nil && s.bombardOrder.ref.Callback == "" {
			return true, nil
		}
		if offer == nil && bombard == nil {
			o, err := strategicOpportunityAtCallback(*s.state, ref, s.runtime)
			if err != nil {
				return false, err
			}
			if o != nil {
				if s.combat == nil {
					return true, nil
				}
				if err := s.queueNativeFieldCombat(ref, *o); err != nil {
					return false, err
				}
			} else if s.combat != nil {
				return false, ErrNativeSourceFrameUnavailable
			}
		}
		if err := s.finishSourceMatchingActions(ref, bombardChecked); err != nil {
			return false, err
		}
	}
	// Final opportunity/disband/army-execution effects are handled explicitly;
	// they are not skipped merely because all target priorities are unknown.
	// The final action handler queues a real Director end only for an actual
	// non-stop AI actor. Countdown/positive action-wait branches stay guarded.
	if err := s.finishCurrentSourceEvent(); err != nil {
		return false, err
	}
	if err := s.check(); err != nil {
		return false, err
	}
	return false, nil
}

// Check the session's matching inputs as well as the persisted frame. Session
// rules are a separate borrowed root; do not substitute a content hash check.
func (s *nativeSourceResolutionSession) matchCallbackWithAdmission(kind NativeSourceCallbackKind, b *matchingPrefixAdmission) (NativeSourceCallbackReference, error) {
	if err := matchingInputsWithAdmission(*s.state, s.actor, s.runtime, b); err != nil {
		return NativeSourceCallbackReference{}, err
	}
	state := *s.state
	if state.NativeSourcePreflight || state.NativeSourceTurn.Events == nil {
		return NativeSourceCallbackReference{}, ErrNativeSourceFrameUnavailable
	}
	pinned, err := readOnlyRuntimeForState(state)
	if err != nil {
		return NativeSourceCallbackReference{}, err
	}
	if !rules.EqualRuntimeRules(pinned, s.runtime) {
		return CurrentNativeSourceCallbackReference(state, s.actor, kind)
	}
	// Match inputs validated the middle (scheduler) section. Nothing can write
	// or poll a borrowed context between that check and this frame binding.
	if err := validateNativeSourceTurnBeforeScheduler(state, pinned); err != nil {
		return NativeSourceCallbackReference{}, err
	}
	if err := validateNativeSourceTurnAfterScheduler(state, pinned); err != nil {
		return NativeSourceCallbackReference{}, err
	}
	return callbackReferenceForValidatedTurn(state, s.actor, kind, pinned)
}
