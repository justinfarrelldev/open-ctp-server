package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceRetainedMoveCommitment(ctx context.Context, state State, actor string, w *NativeSourceSchedulerWork, r *rules.RuntimeRules) (*NativeSourceMatchingPass, retail.ScheduleCheckpoint, error) {
	var zero retail.ScheduleCheckpoint
	if w == nil || w.Matching == nil || w.Matching.Move == nil || !w.Matching.Move.Complete || w.Matching.ClearOnly != nil || w.Matching.Founding != nil || w.TotalAgents != 1 || (w.CommittedAgents < 0 || w.CommittedAgents > 1) || len(w.Squads) != 1 || len(w.Squads[0].Agents) != 1 || len(w.NewSquads) != 0 || len(w.Matches) == 0 {
		return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	p := w.Matching.Move
	a := w.Squads[0].Agents[0]
	if a.Dead || a.ID != p.ArmyID || w.Squads[0].ID != a.ID {
		return nil, zero, ErrNativeSourceFrameUnavailable
	}
	for _, plan := range w.Matches {
		if plan.SquadID != a.ID {
			return nil, zero, ErrNativeSourceFrameUnavailable
		}
	}
	schedule, err := nativeSourceMatchingSchedule(ctx, state, actor, w.Matching, r)
	if err != nil {
		return nil, zero, err
	}
	cp := schedule.Checkpoint()
	if err = validateNativeSourceMatchedMoveRecord(state, actor, w.Matching, cp); err != nil {
		return nil, zero, err
	}
	army, alive := armyByID(&state, p.ArmyID)
	unit, aliveUnit := unitByID(state, p.UnitID)
	if !alive || !aliveUnit || army.OwnerID != actor || !nativeArmyOrdersKnownEmpty(*army) || unit.TileID != p.ToTileID {
		return nil, zero, ErrNativeSourceTurnCallbacksUnavailable
	}
	return w.Matching, cp, nil
}
// A retained cycle may have consumed a founder while preserving a different
// army's completed movement. Follow the same founder death/command lineage.
func completedArmyWriter(work *NativeSourceSchedulerWork, pass *NativeSourceMatchingPass) *NativeSourceMatchingPass {
	if pass == nil || pass.Completion == nil {
		return pass
	}
	writer := historicalFoundingPass(work, pass.Callback, pass.Completion.FoundingDigest)
	if writer == nil || writer.Paired == nil || writer.Move == nil || !writer.Move.Complete {
		return nil
	}
	return writer
}

func nativeSourceCompletedTaskArmy(pass *NativeSourceMatchingPass) (string, uint64, bool) {
	if pass == nil {
		return "", 0, false
	}
	if p := pass.ClearOnly; p != nil && p.ClearCallback != nil {
		return p.ArmyID, p.ClearCallback.FrameGeneration, true
	}
	if p := pass.Move; p != nil && p.Complete && len(p.Steps) == 4 {
		return p.ArmyID, p.Steps[3].FrameGeneration, true
	}
	return "", 0, false
}
