package engine

import (
	"context"
	"reflect"
	"sync/atomic"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// One completed BeginScheduler transition. Never used to read the current
// waiting Sort, execute a command, or across caller polls.
// The exact provenance key already owns the policies, players, historical
// geometry, goals and observation. Three exact checkpoints bind both ends
// and all allocation input rows, not merely their advertised digests.
type archivedHumanSort struct {
	wire           *archivedHumanSortWire
	inputs         humanSortBidInputs
	identity       retail.ScheduleIdentity
	previous, next *NativeSourceMatchingPass
	checkpoint     passCheckpoint
	digest         string
}

type archivedHumanSortCache struct {
	recent atomic.Pointer[archivedHumanSort]
}

var archivedHumanSorts archivedHumanSortCache

func (c *archivedHumanSortCache) validate(refs *nativeSchedulerReferenceValidator, w *NativeSourceSchedulerWork, link nativeSourceHumanSortHistoryLink) error {
	ctx := context.Background()
	h := link.sorted
	if c != nil && c.recent.Load().matches(refs, w, link) {
		return nil
	}
	read, err := refs.humanSortTransition(ctx, w, h, link.previous, link.next)
	if err != nil || c == nil || link.wire != nil && !link.wire.cacheable() || !archiveWithoutGoalRemoval(w, h) || !plainArchivedHumanPass(link.previous) || !plainArchivedHumanPass(link.next) || len(h.Checkpoint.raw) > 1<<20 {
		return err
	}
	k := humanSortBidInputs{actor: refs.actor, pin: refs.state.Rules, players: refs.state.Players, provenance: h.Provenance, runtime: refs.runtime, squads: read.replay.Input.Squads}
	if exact := k.lookup(); exact != nil {
		c.recent.Store(&archivedHumanSort{
			wire: link.wire, inputs: exact.inputs, identity: nativeSourceMatchingIdentity(refs.state, refs.actor, h.Callback),
			previous: cloneNativeSourceMatchingPass(link.previous), next: cloneNativeSourceMatchingPass(link.next),
			checkpoint: h.Checkpoint, digest: h.Digest,
		})
	}
	return nil
}

// Matches the removal projection only for a predecessor with no removals.
// Other transitions' receipts neither invalidate this link nor enter its key.
func archiveWithoutGoalRemoval(w *NativeSourceSchedulerWork, h *NativeSourceHumanSort) bool {
	if len(w.GoalRemovals) > maxNativeSourceGoals {
		return false
	}
	for _, r := range w.GoalRemovals {
		if r.PreviousDigest == h.PreviousDigest {
			return false
		}
	}
	return true
}

// Bound the retained record size; do not admit variants with nested writers.
func plainArchivedHumanPass(p *NativeSourceMatchingPass) bool {
	return p != nil && p.Human && len(p.Checkpoint.raw) <= 1<<20 && p.Founding == nil && p.Batch == nil && p.Move == nil && p.ClearOnly == nil && p.Completion == nil && p.Paired == nil && p.NoActionTail == nil && p.RuinFollowup == nil
}

func (e *archivedHumanSort) matches(refs *nativeSchedulerReferenceValidator, w *NativeSourceSchedulerWork, link nativeSourceHumanSortHistoryLink) bool {
	h := link.sorted
	s := refs.state
	if e == nil || s.AIControl == nil || h.Provenance == nil || h.Callback != e.inputs.provenance.Callback || h.Digest != e.digest || h.PreviousDigest != e.previous.Digest || e.identity != nativeSourceMatchingIdentity(s, refs.actor, h.Callback) {
		return false
	}
	if e.checkpoint != h.Checkpoint || !reflect.DeepEqual(link.previous, e.previous) || !reflect.DeepEqual(link.next, e.next) || !archiveWithoutGoalRemoval(w, h) {
		return false
	}
	// Squads are inside the exact Sort checkpoint. Rebind every other input
	// against this read, even when revision, digest and pointers match.
	k := humanSortBidInputs{actor: refs.actor, pin: s.Rules, players: s.Players, provenance: h.Provenance, runtime: refs.runtime, squads: e.inputs.squads}
	if link.wire != nil {
		if link.wire != e.wire {
			return false
		}
		// The archived observation and checkpoint are sealed together. Compare only
		// the live part of the historical bid inputs, not their historical graphs.
		if !rules.EqualRuntimeRules(k.runtime, e.inputs.runtime) || k.actor != e.inputs.actor || !reflect.DeepEqual(k.pin, e.inputs.pin) || !reflect.DeepEqual(k.players, e.inputs.players) {
			return false
		}
	} else if !e.inputs.equal(k) {
		return false
	}
	// All ranked producer rows used this Sort callback. The matched successor
	// bounds its kernel pass serial; its reference still must be historical.
	// Miss on any failed join to preserve cold validation's first error.
	if refs.validate(h.Callback) != nil || refs.validateMatchingReference(link.previous) != nil || refs.validateMatchingReference(link.next) != nil {
		return false
	}
	// The exact Map was admitted with these players and runtime. Its turn,
	// round and invocation equal the validated Sort's, and its generation is
	// earlier. These bounds therefore still hold for this validated cursor.
	// Grid is the only live geometric input to the historical goal kernels.
	cursor, err := refs.readActorCursor()
	return err == nil && cursor != nil && s.Topology != nil && *s.Topology == h.Provenance.Grid && refs.humanSortCursorJoins(h.Provenance, h.Callback, cursor) == nil
}
