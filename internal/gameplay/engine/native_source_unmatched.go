package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A ranked goal need not have any eligible squad or route. This records an
// actual exhausted allocation, not a successful order and not a synthetic PASS.
func nativeSourceNoMatchResult(cp retail.ScheduleCheckpoint) bool {
	return cp.Done && cp.Serial == 0 && cp.Pending == nil && cp.LastReceipt == nil && cp.Cursor == len(cp.Allocation.Plans) && len(cp.Allocation.Committed) == 0 && cp.Allocation.ReleasedGoalID == ""
}

func validateNativeNoMatch(p *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint) error {
	if !p.NoMatch || p.Human || p.Move != nil || p.ClearOnly != nil || p.Founding != nil || p.Paired != nil || p.Completion != nil || p.NoActionTail != nil || p.RuinFollowup != nil || p.SelectionBounds != nil || !nativeSourceNoMatchResult(cp) {
		return ErrNativeSourceFrameUnavailable
	}
	s, err := retail.NewSchedule(context.Background(), cp.Identity, cp.Input)
	if err != nil {
		return err
	}
	s, task, err := s.Next(context.Background())
	if err != nil {
		return err
	}
	if task != nil {
		return ErrNativeSourceFrameUnavailable
	}
	_, digest, err := retail.EncodeSchedule(s)
	if err != nil {
		return err
	}
	if digest != p.Digest {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// A no-offer has no external task reference. Preserve the pass only when it
// actually changed a strength cache; identical retries need no history entry.
func retireNativeSourceNoMatch(ctx context.Context, state State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) error {
	cp, err := nativeSourceMatchingSchedule(ctx, state, actor, w.Matching, r)
	if err != nil {
		return err
	}
	for _, write := range cp.Checkpoint().Allocation.StrengthWrites {
		if write.Before != write.After {
			if len(w.MatchingHistory) >= maxNativeSourceGoals {
				return ErrNativeSourceFrameUnavailable
			}
			w.MatchingHistory = append(w.MatchingHistory, cloneNativeSourceMatchingPass(w.Matching))
			break
		}
	}
	w.Matches = []retail.AllocationPlan{}
	w.Matching = nil
	w.Sort = nil
	return nil
}
