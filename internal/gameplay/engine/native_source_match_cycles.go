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
func nativeSourceUnrankedMatchInputs(state State, actor string, runtime *rules.RuntimeRules) error {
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
	if err := validateNativeSourceSchedulerState(state, runtime); err != nil {
		return err
	}
	slot := state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	if slot.Work == nil || slot.Work.LastGoalChanges == nil || slot.Work.MaxUndercommitted == nil || (len(slot.NewGoals) != 0 && !nativeSourceMatchingFounded(state, actor, slot.Work)) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, goal := range slot.Goals {
		if !nativeSourceUnrankedGoal(goal) {
			if goal.Evaluation != nil && goal.Evaluation.Explore != nil {
				if err := validateNativeSourceExploreDecision(state, actor, goal, runtime); err != nil {
					return err
				}
			} else if goal.Evaluation != nil && goal.Evaluation.Hut != nil {
				if err := validateNativeSourceHutDecision(goal, nil, newNativeSchedulerReferenceValidator(state, actor, runtime)); err != nil {
					return err
				}
			} else if goal.Evaluation != nil && goal.Evaluation.City != nil {
				if err := validateNativeSourceCityEvaluation(state, actor, goal, runtime); err != nil {
					return err
				}
			} else if err := validateNativeSourceSettlementEvaluation(state, actor, goal, runtime); err != nil {
				return err
			}
		}
		if goal.Evaluation.Unavailable == "unjoined-city-map" && !nativeSourceCityEvaluationPrecedesCurrentAgents(goal.Evaluation.Callback, slot.Work) {
			return ErrNativeSourceTurnCallbacksUnavailable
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
func (s *nativeSourceResolutionSession) runUnrankedSquadChanges() error {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if err = trial.runUnrankedSquadChangesInTrial(); err != nil {
		return err
	}
	if err = unchanged(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}

func (s *nativeSourceResolutionSession) runUnrankedSquadChangesInTrial() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceUnrankedMatchInputs(*s.state, s.actor, s.runtime); err != nil {
		return err
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackProcessSquadChanges)
	if err != nil {
		return err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return err
	}
	if err := trial.processNativeSourceSquads(ref); err != nil {
		return err
	}
	if err := enterNativeSourceCallback(trial.state, NativeSourceCallbackMatchResources); err != nil {
		return err
	}
	if err := s.check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
func (s *nativeSourceResolutionSession) runUnrankedMatchingCycle() (*NativeParticipantProgressAdmission, error) {
	trial, unchanged, err := s.ownedCallbackTrial()
	if err != nil {
		return nil, err
	}
	offer, err := trial.runUnrankedMatchingCycleInTrial()
	if err != nil {
		return nil, err
	}
	if err = unchanged(); err != nil {
		return nil, err
	}
	if offer {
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
	*s.state = *trial.state
	s.refuelMove = trial.refuelMove
	s.bombardOrder = trial.bombardOrder
	return nil, nil
}

func (s *nativeSourceResolutionSession) runUnrankedMatchingCycleInTrial() (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	if !s.processing {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := nativeSourceUnrankedMatchInputs(*s.state, s.actor, s.runtime); err != nil {
		return false, err
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackMatchResources)
	if err != nil {
		return false, err
	}
	if err := ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return false, err
	}
	cycles, err := nativeSourceMatchingCycles(s.runtime)
	if err != nil {
		return false, err
	}
	if ref.MatchCycle < 0 || ref.MatchCycle >= cycles {
		return false, ErrNativeSourceFrameUnavailable
	}
	before, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return false, err
	}
	trial, err := s.cloneTrial()
	if err != nil {
		return false, err
	}
	player, _ := playerByIDValue(*trial.state, s.actor)
	slot := &trial.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	moved := nativeSourceMovedCycles(s.actor, slot.Work, ref)
	clearOnly := nativeSourceClearOnlyCycles(*trial.state, s.actor, slot.Work, ref)
	empty := slot.Work.Matching != nil && slot.Work.Matching.NoMatch && slot.Work.Matching.Callback == ref
	written := batchOwnsRound(slot.Work, ref) || empty || nativeSourceHumanMatchingCurrent(*trial.state, s.actor, slot.Work, ref) || nativeSourceRetainedFoundingCurrent(*trial.state, s.actor, slot.Work, ref)
	for _, goal := range slot.Goals {
		// A ranked target is not an empty allocation. Its positive producer
		// must route through actual bids/commit/task execution, never disappear
		// through this no-ranked-goal compatibility branch.
		if !nativeSourceUnrankedGoal(goal) && !clearOnly && !moved && !written && !(nativeSourceMatchingFounded(*trial.state, s.actor, slot.Work) && slot.Work.TotalAgents == 0 && slot.Work.CommittedAgents == 0 && len(slot.Work.Squads) == 0 && len(slot.Work.NewSquads) == 0 && len(slot.Work.Matches) == 0) {
			return false, fmt.Errorf("ranked source MatchResources task execution: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
	}
	if moved {
		if err := trial.replayNativeSourceMovedCycle(slot, ref); err != nil {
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
			sch, err := nativeSourceMatchingSchedule(s.ctx, *trial.state, s.actor, p, s.runtime)
			if err != nil {
				return false, err
			}
			if err := checkNativeSourceBatchExhaustion(p, ref, sch.Checkpoint()); err != nil {
				return false, err
			}
		}
		if err := validateNativeSourceMatchingWork(*trial.state, s.actor, slot.Work, s.runtime); err != nil {
			return false, err
		}
	} else {
		// Scheduler::Match_Resources712 breaks BEFORE the first plan when
		// committed_agents >= total_agents. The sole actual commitment remains;
		// do not erase its ranked matches through an EMPTY-goal allocation.
		// Only classification has run since ClearOrders. Free_Undercommitted
		// sees the same goal/force/commitment inputs and the already-proven
		// no-release result (the selected DEFEND goal is incremental).
		schedule, err := nativeSourceMatchingSchedule(s.ctx, *trial.state, s.actor, slot.Work.Matching, s.runtime)
		if err != nil {
			return false, err
		}
		cp := schedule.Checkpoint()
		if !cp.Done || cp.Pending != nil || cp.Allocation.ReleasedGoalID != "" || cp.Allocation.HighestUndercommitted != retail.BadUtility {
			return false, ErrNativeSourceFrameUnavailable
		}
	}
	if ref.MatchCycle+1 < cycles {
		if err := trial.insert(nativeSourceTail, NativeSourceEvent{Kind: NativeSourceEventProcessMatches, Actor: s.actor, MatchCycle: ref.MatchCycle + 1}); err != nil {
			return false, err
		}
	}
	if ref.MatchCycle+1 == cycles {
		offer, err := nativeSourceRefuelOfferAtCallback(*trial.state, ref, s.runtime)
		if err != nil {
			return false, err
		}
		if offer != nil && s.refuelMove.ref.Callback == "" {
			// Yield before any opportunity, rush, army execution or Director
			// write. The accepted ordinary body will re-enter this exact event.
			return true, nil
		}
		bombard, bombardChecked, err := nativeSourceBombardOfferAtCallback(*trial.state, ref, s.runtime)
		if err != nil {
			return false, err
		}
		if bombard != nil && s.bombardOrder.ref.Callback == "" {
			return true, nil
		}
		if offer == nil && bombard == nil {
			o, err := strategicOpportunityAtCallback(*trial.state, ref, s.runtime)
			if err != nil {
				return false, err
			}
			if o != nil {
				if trial.combat == nil {
					return true, nil
				}
				if err := trial.queueNativeFieldCombat(ref, *o); err != nil {
					return false, err
				}
			} else if trial.combat != nil {
				return false, ErrNativeSourceFrameUnavailable
			}
		}
		if err := trial.finishSourceMatchingActions(ref, bombardChecked); err != nil {
			return false, err
		}
	}
	// Final opportunity/disband/army-execution effects are handled explicitly;
	// they are not skipped merely because all target priorities are unknown.
	// The final action handler queues a real Director end only for an actual
	// non-stop AI actor. Countdown/positive action-wait branches stay guarded.
	if err := trial.finishCurrentSourceEvent(); err != nil {
		return false, err
	}
	if err := s.check(); err != nil {
		return false, err
	}
	after, err := nativeWorldRuntimeSnapshot(*s.state, s.runtime)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(before, after) {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := s.ctx.Err(); err != nil {
		return false, err
	}
	*s.state = *trial.state
	s.refuelMove = trial.refuelMove
	s.bombardOrder = trial.bombardOrder
	return false, nil
}
