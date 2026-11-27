package engine

import (
	"context"
	"fmt"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

func (s *nativeSourceResolutionSession) checkNativeSourceMatchedMoveOffer(admitted *NativeParticipantProgressAdmission) error {
	var ref NativeSourceCallbackReference
	if admitted.lockedIntent && s.ctx == context.Background() {
		if err := admitted.verifyIntentCallback(*s.state); err != nil {
			return err
		}
		ref = *admitted.origin.scope.SourceCallback
	} else {
		var err error
		ref, err = CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackMatchResources)
		if err != nil {
			return err
		}
	}
	cycles, err := nativeSourceMatchingCycles(s.runtime)
	if err != nil {
		return err
	}
	if ref.MatchCycle+1 >= cycles {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	player, _ := playerByIDValue(*s.state, s.actor)
	slot := s.state.NativeSourceTurn.Scheduler.Slots[*player.NativeIndex]
	if slot.Work == nil || slot.Work.Matching == nil || slot.Work.Matching.Callback != ref {
		return ErrNativeSourceFrameUnavailable
	}
	schedule, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, slot.Work.Matching, s.runtime)
	if err != nil {
		return err
	}
	var move moveUnitPayload
	if err := decodePayload(admitted.proposal.Payload, &move); err != nil {
		return err
	}
	if len(move.Path) != 1 || move.TargetX != nil || move.TargetY != nil {
		return ErrNativeSourceFrameUnavailable
	}
	// MoveOrder takes NextSerial; the next ProcessMatches follows it at TAIL.
	terminal, _, err := resolveNativeSourceMatchedMoveTail(s.ctx, schedule, ref, slot.Goals, s.state.NativeSourceTurn.Events.NextSerial+1)
	if err != nil {
		return err
	}
	return nativeSourceCheckMovedExplorationGoal(*s.state, s.actor, slot.Goals, terminal.Checkpoint(), move.Path[0])
}

func (s *nativeSourceResolutionSession) replayNativeSourceMovedCycle(slot *NativeSourceSchedulerSlot, ref NativeSourceCallbackReference) error {
	w := slot.Work
	previous, err := nativeSourceMatchingSchedule(s.ctx, *s.state, s.actor, w.Matching, s.runtime)
	if err != nil {
		return err
	}
	cp := previous.Checkpoint()
	if len(cp.Input.Squads) != int(w.TotalAgents) || len(w.NewSquads) != 0 || !reflect.DeepEqual(cp.Allocation.Plans, w.Matches) || len(cp.Allocation.Committed) != int(w.CommittedAgents) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := nativeSourceCheckMovedExplorationGoal(*s.state, s.actor, slot.Goals, cp, w.Matching.Move.ToTileID); err != nil {
		return err
	}
	return proveNativeSourceMovedCycleExhaustion(s.ctx, previous, slot.Goals, ref.EventSerial)
}

func resolveNativeSourceMatchedMoveTail(ctx context.Context, pending *retail.Schedule, ref NativeSourceCallbackReference, goals []NativeSourceGoal, nextPass uint64) (*retail.Schedule, *NativeSourceMatchingNoActionTail, error) {
	task := pending.Checkpoint().Pending
	if !nativeSourceTaskCanAct(task) || len(task.AgentIDs) != 1 {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	terminal, witness, err := resolveNativeSourceMatchingNoActionTail(ctx, pending, retail.ExecutionOutcome{TaskID: task.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: task.AgentIDs[0], Executable: false}}}, ref)
	if err != nil {
		return nil, nil, fmt.Errorf("matched MoveUnit cannot resolve the remaining MatchResources tasks: %w", err)
	}
	if err := proveNativeSourceMovedCycleExhaustion(ctx, terminal, goals, nextPass); err != nil {
		return nil, nil, err
	}
	return terminal, witness, nil
}

// The next real ProcessMatches does not sort/reset/rebid unchanged squads.
// Replay the retained plans from their head, including AlreadyMoved and the
// release tail. Since this branch publishes no new matching data, the whole
// allocation must be unchanged; a new executable task is not a no-op.
func proveNativeSourceMovedCycleExhaustion(ctx context.Context, previous *retail.Schedule, goals []NativeSourceGoal, pass uint64) error {
	prior := previous.Checkpoint()
	if prior.Allocation.ReleasedGoalID != "" || prior.Allocation.HighestUndercommitted != retail.BadUtility {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for _, goal := range goals {
		if nativeSourceUnrankedGoal(goal) && len(prior.Allocation.Committed) < len(prior.Input.Squads) {
			// The first selected task's priority proof did not exclude a lower
			// unavailable goal from later consideration with spare squads.
			return fmt.Errorf("matched MoveUnit cannot exclude an unranked follow-on: %w", ErrNativeSourceTurnCallbacksUnavailable)
		}
	}
	identity := prior.Identity
	identity.Pass = pass
	next, err := retail.ResumeRetainedCycle(ctx, previous, identity, nil)
	if err != nil {
		return err
	}
	terminal, _, err := drainNativeSourceMatchingNoActionTail(ctx, next)
	if err != nil {
		return fmt.Errorf("matched MoveUnit cannot resolve a later MatchResources cycle: %w", err)
	}
	if !reflect.DeepEqual(terminal.Checkpoint().Allocation, prior.Allocation) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

// CTPGoal::Execute_Task tests completion before ALREADY_MOVED. A retained
// exploration goal visited by the move is invalid, not an AlreadyMoved task.
// The prospective destination becomes explored in the ordinary movement body.
func nativeSourceCheckMovedExplorationGoal(state State, actor string, goals []NativeSourceGoal, cp retail.ScheduleCheckpoint, destination string) error {
	if len(cp.Allocation.Committed) >= len(cp.Input.Squads) {
		return nil // source stops before visiting any plan
	}
	for _, goal := range goals {
		if goal.Evaluation == nil || goal.Evaluation.Explore == nil {
			continue
		}
		for _, entry := range cp.Allocation.Committed {
			if entry.GoalID != nativeSourceGoalAllocationID(goal) {
				continue
			}
			for _, tile := range state.Tiles {
				if tile.X != goal.X || tile.Y != goal.Y {
					continue
				}
				if tile.ID == destination {
					return ErrNativeSourceTurnCallbacksUnavailable
				}
				for _, seen := range state.Fog {
					if seen.PlayerID == actor && seen.TileID == tile.ID {
						return ErrNativeSourceTurnCallbacksUnavailable
					}
				}
				break
			}
		}
	}
	return nil
}
