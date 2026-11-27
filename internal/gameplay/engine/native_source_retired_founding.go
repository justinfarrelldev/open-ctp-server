package engine

import (
	"context"
	"encoding/json"
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/replaycache"
)

// The founding and subsequent retained cycles have one physical writer and no
// intervening move, sort or independent matching cycle. All kernel inputs in
// this prefix are in the exact pass records. The live joins are checked below.
func retiredFoundingPrefix(history []*NativeSourceMatchingPass) []*NativeSourceMatchingPass {
	for i, p := range history {
		if p == nil || p.Human || p.Batch != nil || p.ClearOnly != nil || p.RuinFollowup != nil || p.NoMatch || p.SelectionBounds != nil {
			return history[:i]
		}
		if i == 0 {
			if p.Founding == nil || p.Completion != nil || !closedFoundingMove(p) {
				return history[:i]
			}
			continue
		}
		if i == maxRetiredFoundingPrefix || p.Paired != nil || p.Move != nil || p.Completion == nil || p.Completion.FoundingDigest != history[0].Digest || p.Founding != nil || p.NoActionTail != nil {
			return history[:i]
		}
	}
	return history
}

// The paired writer may retire only after both physical orders and all four
// move callbacks. In particular the queued two-command frontier is not history.
func closedFoundingMove(p *NativeSourceMatchingPass) bool {
	if p.Paired == nil {
		return p.Move == nil
	}
	return p.Move != nil && p.Move.Complete && len(p.Move.Steps) == 4 && p.Founding.ClearConsumed && p.Founding.OrderConsumed && p.NoActionTail == nil
}

const maxRetiredFoundingPrefix = 8

type retiredFoundingSeals [maxRetiredFoundingPrefix]*matchingPassSeal

type retiredFoundingReplay struct {
	seals            atomic.Pointer[retiredFoundingSeals]
	identity         retail.ScheduleIdentity
	passes           []*NativeSourceMatchingPass
	deaths           []NativeSourceAgentDeath
	goalID           string
	retainedGoalType string // unique type of goalID in the exact founding checkpoint, if present
	remove           bool
}

// At most 32 immutable receipts of <=256 KiB serialized input. Looking up a
// digest only selects a candidate; aliases in the caller are never retained.
type retiredFoundingCache struct {
	sync.RWMutex
	entries [32]*retiredFoundingReplay
	next    int
}

var retiredFoundings retiredFoundingCache

func (c *retiredFoundingCache) remember(v *nativeMatchingWorkValidation, prefix []*NativeSourceMatchingPass) {
	if len(prefix) < 2 || v.founding != prefix[0] {
		return
	}
	first := prefix[0]
	// Avoid serializing large checkpoints just to discover they are ineligible.
	for _, p := range prefix {
		if !replaycache.Eligible(p.Checkpoint.bytes(), p.Digest) {
			return
		}
	}
	if paired := first.Paired; paired != nil && (!replaycache.Eligible(paired.FirstCheckpoint, paired.FirstDigest) || !replaycache.Eligible(first.Move.BeforeCheckpoint.bytes(), first.Move.BeforeDigest)) {
		return
	}
	if tail := first.NoActionTail; tail != nil && (!replaycache.Eligible(tail.BeforeCheckpoint, tail.BeforeDigest) || !replaycache.Eligible(tail.PhysicalCheckpoint, tail.PhysicalDigest)) {
		return
	}
	raw, err := json.Marshal(struct {
		Passes []*NativeSourceMatchingPass
		Deaths []NativeSourceAgentDeath
	}{prefix, v.work.AgentDeaths})
	if err != nil || len(raw) > 256<<10 {
		return
	}
	owned := cloneNativeSourceSchedulerWork(&NativeSourceSchedulerWork{AgentDeaths: v.work.AgentDeaths})
	entry := &retiredFoundingReplay{
		identity: nativeSourceMatchingIdentity(v.state, v.actor, first.Callback),
		passes:   cloneRetiredFoundingPrefix(prefix), deaths: owned.AgentDeaths, goalID: v.goalID, remove: v.remove,
	}
	// The live goal can disappear at a later Begin. Record what the original
	// checkpoint actually contained, never the current city's goal type.
	if schedule, err := retail.DecodeSchedule(context.Background(), first.Checkpoint.raw, first.Digest, entry.identity); err == nil {
		entry.retainedGoalType, _ = uniqueAllocationGoalType(schedule.Checkpoint().Input.Goals, entry.goalID)
	}
	c.Lock()
	c.entries[c.next] = entry
	c.next = (c.next + 1) % len(c.entries)
	c.Unlock()
}

// Return the longest proven prefix. Appending one more cycle must not force
// earlier cycles through the retail replay again.
func (c *retiredFoundingCache) validatedPrefix(v *nativeMatchingWorkValidation, prefix []*NativeSourceMatchingPass) int {
	if len(prefix) < 2 || v.state.AIControl == nil {
		return 0
	}
	first := prefix[0]
	identity := nativeSourceMatchingIdentity(v.state, v.actor, first.Callback)
	c.RLock()
	entries := c.entries
	c.RUnlock()
	best := longestRetiredPrefix(entries, identity, prefix, v.work.AgentDeaths, v.work.MatchingHistory)
	if best == nil {
		return 0
	}
	n := len(best.passes)
	last := prefix[n-1]

	// All MatchResources refs in the validated prefix share a turn, round,
	// invocation and identity. Only serial, generation and cycle advance.
	// The last ref bounds all clocks; the first may carry an AI-only tail.
	s := v.state
	if v.validateMatchingReference(first) != nil || v.validateMatchingReference(last) != nil || validateNativeSourceMatchedFoundingOrders(s, v.actor, first) != nil {
		return 0
	}
	// Exact terminal steps bind the increasing serial/generation sequence. The
	// two accepted command clocks are independent of MatchResources chronology.
	if paired := first.Paired; paired != nil && (paired.Revision > s.Revision || paired.Sequence > s.EventSequence || first.Move.UnitsSerial >= s.NativeSourceTurn.Events.NextSerial || first.Move.Steps[3].FrameGeneration > s.NativeSourceTurn.Generation) {
		return 0
	}
	if p := v.work.Matching; p != nil && p.Callback.FrameGeneration <= last.Callback.FrameGeneration {
		return 0
	}
	// Exact passes/deaths preserve the kernel predecessor, founding lookup
	// and removed-squad projection. They do not prove the live policy or
	// that those dead units/armies are still absent. A failed join is a
	// miss: the cold path returns the original first validation error.
	remove, err := v.preparation.completionPolicy(context.Background(), s, v.actor, best.goalID, first, v.runtime, best.retainedGoalType)
	if err != nil || remove != best.remove {
		return 0
	}
	deaths, err := v.validateAgentDeaths(v.work)
	if err != nil {
		return 0
	}
	v.founding, v.goalID, v.remove, v.deaths = first, best.goalID, best.remove, deaths
	return n
}

func longestRetiredPrefix(entries [32]*retiredFoundingReplay, identity retail.ScheduleIdentity, prefix []*NativeSourceMatchingPass, deaths []NativeSourceAgentDeath, history matchingHistory) *retiredFoundingReplay {
	// retiredFoundingPrefix admits at most eight passes. Search by length
	// before touching any nested checkpoints; ties retain cache slot order.
	for n := len(prefix); n >= 2; n-- {
		for _, e := range entries {
			if e == nil || len(e.passes) != n || e.identity != identity || e.passes[n-1].Digest != prefix[n-1].Digest {
				continue
			}
			if e.matchesRows(prefix[:n], history) && reflect.DeepEqual(e.deaths, deaths) {
				return e
			}
		}
	}
	return nil
}

// A positive content comparison binds only these immutable rows. It says
// nothing about deaths, live units, callback clocks or the current policy.
func (e *retiredFoundingReplay) matchesRows(rows []*NativeSourceMatchingPass, history matchingHistory) bool {
	if len(history) < len(rows) || len(rows) > maxRetiredFoundingPrefix {
		return reflect.DeepEqual(e.passes, rows)
	}
	var current retiredFoundingSeals
	previous := e.seals.Load()
	for i, row := range rows {
		h := history[i]
		if h == nil || h.record == nil || h.record.seal == nil || h.borrow() != row {
			return reflect.DeepEqual(e.passes, rows)
		}
		current[i] = h.record.seal
		if previous != nil && previous[i] == current[i] {
			continue
		}
		if !reflect.DeepEqual(e.passes[i], row) {
			return false
		}
	}
	if previous == nil || current != *previous {
		installed := current
		e.seals.Store(&installed)
	}
	return true
}

func cloneRetiredFoundingPrefix(prefix []*NativeSourceMatchingPass) []*NativeSourceMatchingPass {
	out := make([]*NativeSourceMatchingPass, len(prefix))
	for i, p := range prefix {
		out[i] = cloneNativeSourceMatchingPass(p)
	}
	return out
}
