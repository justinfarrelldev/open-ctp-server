package engine

import (
	"errors"
	"slices"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// Child writers have stricter continuation contracts than one-step moves.
// Yield to one only when its real tail is admissible; otherwise release the
// unissued order explicitly, without misreporting a failed route.
func (s *nativeSourceResolutionSession) batchChildWriterEligible(sch *retail.Schedule, goals []NativeSourceGoal, ref NativeSourceCallbackReference) (bool, error) {
	cp := sch.Checkpoint()
	t := cp.Pending
	if !nativeSourceTaskCanAct(t) || len(t.AgentIDs) != 1 || cp.Serial != 1 || cp.LastReceipt != nil {
		return false, nil
	}
	for _, g := range goals {
		if nativeSourceGoalAllocationID(g) != t.GoalID || g.Evaluation == nil {
			continue
		}
		army, ok := armyByID(s.state, t.AgentIDs[0])
		if !ok || len(army.UnitIDs) != 1 {
			return false, ErrNativeSourceFrameUnavailable
		}
		unit, ok := unitByID(*s.state, army.UnitIDs[0])
		if !ok {
			return false, ErrNativeSourceFrameUnavailable
		}
		if g.Evaluation.City != nil {
			city, ok := cityByID(*s.state, g.TargetCityID)
			if !ok {
				return false, ErrNativeSourceFrameUnavailable
			}
			if city.TileID == unit.TileID {
				return len(cp.Input.Squads) == 1, nil
			}
		}
		target, _ := nativeSourceSettlementPosition(*s.state, g)
		if g.Evaluation.Settlement != nil && target.ID == unit.TileID {
			if ref.MatchCycle == 0 && len(s.state.NativeSourceTurn.Events.Queue) == 0 {
				if _, err := nativeSourcePairedPending(s.ctx, sch, t.ID, t.AgentIDs[0]); err == nil {
					return true, nil
				}
			}
			_, _, err := resolveNativeSourceMatchingNoActionTail(s.ctx, sch, retail.ExecutionOutcome{TaskID: t.ID, Status: retail.TaskInProgress, Agents: []retail.AgentExecution{{AgentID: t.AgentIDs[0]}}}, ref)
			if err != nil && !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
				return false, err
			}
			return err == nil, nil
		}
		_, _, err := resolveNativeSourceMatchedMoveTail(s.ctx, sch, ref, goals, s.state.NativeSourceTurn.Events.NextSerial+1)
		if err != nil && !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) {
			return false, err
		}
		return err == nil, nil
	}
	return false, ErrNativeSourceFrameUnavailable
}

// Only give a deferred goal precedence if it was re-priced, selects a real
// child order today, and its actual writer can take over the fresh pass.
func (s *nativeSourceResolutionSession) preferBatchChild(sch *retail.Schedule, w *NativeSourceSchedulerWork, goals []NativeSourceGoal, ref NativeSourceCallbackReference) (*retail.Schedule, error) {
	if len(w.MatchingHistory) == 0 || ref.MatchCycle != 0 || slices.ContainsFunc(goals, func(g NativeSourceGoal) bool { return nativeSourceUnrankedGoal(g) && !nativeSourceFieldGoal(g) }) {
		return sch, nil
	}
	last := w.MatchingHistory[len(w.MatchingHistory)-1].borrow()
	if last == nil || last.Batch == nil || last.Callback.PlayerRound+1 != ref.PlayerRound {
		return sch, nil
	}
	seen := map[string]bool{}
	for _, record := range w.MatchingHistory {
		p := record.borrow()
		if p.Batch == nil || p.Callback.PlayerRound != last.Callback.PlayerRound {
			continue
		}
		for _, o := range p.Batch.Offers {
			g := o.DeferredGoal
			if g == "" || seen[g] {
				continue
			}
			seen[g] = true
			cand, err := sch.PreferDeferredGoal(g)
			if err != nil {
				return nil, err
			}
			pending, t, err := cand.Next(s.ctx)
			if err != nil {
				return nil, err
			}
			if !nativeSourceTaskCanAct(t) || t.GoalID != g || len(t.AgentIDs) != 1 {
				continue
			}
			_, _, err = nativeSourceBatchTask(s.ctx, *s.state, s.actor, goals, t, s.runtime)
			if err != errNativeBatchChildOrder {
				if s.pollContext() != nil {
					return nil, s.pollContext()
				}
				continue
			}
			ok, err := s.batchChildWriterEligible(pending, goals, ref)
			if err != nil {
				return nil, err
			}
			if ok {
				return cand, nil
			}
		}
	}
	return sch, nil
}
