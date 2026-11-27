package engine

import (
	"reflect"
	"slices"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
)

// A completed singleton move can be inspected long after the order queue has
// advanced. The kernel transition and four step receipts depend only on these
// exact bytes, identity and live frontier bounds. No pending or physical
// admission can use this projection. Keep one history and one current row per
// shard; independent games can replace each other without sharing state.
type closedMoveReceipt struct {
	sort      *closedMoveSort
	prior     *retail.Schedule // immutable predecessor for a later sort or completion
	pass      *NativeSourceMatchingPass
	identity  retail.ScheduleIdentity
	plans     []retail.AllocationPlan
	committed []retail.Commitment
}

type closedMoveWindow [8]atomic.Pointer[closedMoveReceipt]

type closedMatchingWindows struct {
	current, retired *closedMoveWindow
	human            *archivedHumanSortCache
}

var schedulerMatchingWindows = closedMatchingWindows{new(closedMoveWindow), new(closedMoveWindow), new(archivedHumanSortCache)}

func (window *closedMoveWindow) cell(v *nativeSchedulerReferenceValidator, p *NativeSourceMatchingPass) *atomic.Pointer[closedMoveReceipt] {
	if window == nil || p == nil || p.Move == nil || !p.Move.Complete || len(p.Move.Steps) != 4 || len(p.Checkpoint.raw) > 1<<20 || len(p.Move.BeforeCheckpoint.raw) > 1<<20 || p.Human || p.Batch != nil || p.NoMatch || p.Paired != nil || p.RuinFollowup != nil || p.Completion != nil || p.NoActionTail != nil || p.ClearOnly != nil || p.SelectionBounds != nil || p.Founding != nil {
		return nil
	}
	actor, ok := playerByIDValue(v.state, v.actor)
	if !ok || actor.NativeIndex == nil || *actor.NativeIndex < 0 {
		return nil
	}
	return &window[*actor.NativeIndex%len(window)]
}

func readClosedMove(cell *atomic.Pointer[closedMoveReceipt], v *nativeSchedulerReferenceValidator, p *NativeSourceMatchingPass) *closedMoveReceipt {
	if cell == nil {
		return nil
	}
	e := cell.Load()
	if e == nil || v.state.AIControl == nil || e.identity != nativeSourceMatchingIdentity(v.state, v.actor, p.Callback) || !reflect.DeepEqual(e.pass, p) {
		return nil
	}
	// Both sequences were strictly increasing when admitted. Miss rather than
	// returning a speculative error: the cold path determines diagnostic order.
	if v.validateMatchingReference(p) != nil || p.Move.UnitsSerial >= v.state.NativeSourceTurn.Events.NextSerial || p.Move.Steps[3].FrameGeneration > v.state.NativeSourceTurn.Generation {
		return nil
	}
	return e
}

func rememberClosedMove(cell *atomic.Pointer[closedMoveReceipt], v *nativeMatchingWorkValidation, p *NativeSourceMatchingPass, cp retail.ScheduleCheckpoint, prior *retail.Schedule) *closedMoveReceipt {
	if cell == nil {
		return nil
	}
	e := &closedMoveReceipt{prior: prior, pass: cloneNativeSourceMatchingPass(p), identity: cp.Identity}
	if prior == nil {
		e.plans, e.committed = cp.Allocation.Plans, cp.Allocation.Committed
		if pred := v.closedSortPredecessor(); pred != nil {
			e.sort = &closedMoveSort{cloneNativeSourceMatchSort(v.work.Sort), pred, sortRemovalIDs(v.work, v.work.Sort)}
		}
	}
	cell.Store(e)
	return e
}

// Successful sort replay still needs the same unique predecessor in the live
// chain and the same goal-removal projection. Only the newest completed move
// is retained: founding/paired and pending-writer sorts take the full path.
type closedMoveSort struct {
	sorted      *NativeSourceMatchSort
	predecessor *closedMoveReceipt
	removals    []string
}

func sortRemovalIDs(w *NativeSourceSchedulerWork, p *NativeSourceMatchSort) []string {
	var ids []string
	for _, entry := range w.GoalRemovals {
		if entry.PreviousDigest == p.PreviousDigest && entry.Callback == p.Callback {
			ids = append(ids, entry.GoalID)
		}
	}
	return ids
}

func (v *nativeMatchingWorkValidation) closedSortPredecessor() *closedMoveReceipt {
	p := v.work.Sort
	prior := v.lastClosedMove
	// BeginScheduler sorts have no subject. Don't retain unrestricted
	// callback text even if a cold reader can validate another spelling.
	if prior == nil || p == nil || p.Callback.SubjectID != "" || len(v.work.GoalRemovals) > maxNativeSourceGoals || len(p.Checkpoint.value().raw) > 1<<20 || p.PreviousDigest != prior.pass.Digest || v.work.Matching.Digest == p.PreviousDigest || v.work.Matching.Callback.FrameGeneration <= p.Callback.FrameGeneration {
		return nil
	}
	count := 0
	for _, record := range v.work.MatchingHistory {
		old := record.borrow()
		if old != nil && old.Digest == p.PreviousDigest {
			count++
		}
	}
	if count != 1 {
		return nil
	}
	return prior
}

func (e *closedMoveSort) matches(v *nativeMatchingWorkValidation) bool {
	p := v.work.Sort
	return e != nil && e.predecessor == v.closedSortPredecessor() && reflect.DeepEqual(p, e.sorted) && slices.Equal(sortRemovalIDs(v.work, p), e.removals) && v.validate(p.Callback) == nil
}
