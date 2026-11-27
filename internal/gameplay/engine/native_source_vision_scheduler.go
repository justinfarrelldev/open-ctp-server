package engine

import (
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// A lexical receipt for runUnitVisionEvents' detached, codec-owned world. It
// is not stored in State or the resolution session, nor returned to callers.
// Only that loop can write the world: one vision record, then the FIFO/header.
// In particular no body, proposal, trial supplied by a caller or general
// candidate State may import this receipt.
type visionSchedulerFrontier struct {
	runtime        *rules.RuntimeRules
	world          *State
	disabled       bool
	changedViewers uint32
	admitted       *NativeSourceTurnState
}

func isVisionEvent(k NativeSourceEventKind) bool {
	return k == NativeSourceEventUnitVision || k == NativeSourceEventCityVision
}

// Matching batches can depend on equality (not just an upper bound) of the
// live generation. Pending paired and ruin proofs can depend on the exact
// Current/queue. Never generalize their validation to a later candidate.
func visionSchedulerWriterEligible(s State) bool {
	h := s.NativeSourceTurn
	if h == nil || h.Events == nil {
		return false
	}
	if e := h.Events.Current; e == nil || !isVisionEvent(e.Kind) || e.Callback != NativeSourceCallbackUnitVision {
		return false
	}
	return schedulerFIFOWithoutProposals(s)
}

func schedulerMatchingNeedsFIFO(w *NativeSourceSchedulerWork) bool {
	if w == nil || w.Matching == nil {
		return false
	}
	p := w.Matching
	return p.Batch != nil || p.Paired != nil || p.RuinFollowup != nil
}

func schedulerFIFOWithoutProposals(s State) bool {
	h := s.NativeSourceTurn
	if h == nil || h.Events == nil || h.Scheduler == nil || len(s.Proposals) != 0 {
		return false
	}
	for _, e := range h.Events.Queue {
		if nativeProposalLifecycleEvent(e.Kind) {
			return false
		}
	}
	if s.NativeDiplomacy != nil {
		for _, a := range s.NativeDiplomacy.Actors {
			if a.Negotiations != nil && a.Negotiations.OutstandingProposals != 0 {
				return false
			}
		}
	}
	return true
}

// UnitData::BeginTurnVision renews one viewer. Scheduler sight consumers
// use Direct|Temporary for their own native slot. Track the actual changed
// bits, not the actor or unit owner; unexpected fields force a cold check.
func (v *visionSchedulerFrontier) observeVision(before, after NativeUnitVision) {
	changed := (before.Direct | before.Temporary) ^ (after.Direct | after.Temporary)
	before.Temporary, before.Radar, before.Indices, before.Duration = after.Temporary, after.Radar, after.Indices, after.Duration
	if before != after {
		v.admitted = nil
		return
	}
	v.changedViewers |= changed
}

func (v *visionSchedulerFrontier) publishAdvance(world *State, h *NativeSourceTurnState, r *rules.RuntimeRules) error {
	if world == nil || world != v.world || r == nil || r != v.runtime {
		return ErrNativeSourceFrameUnavailable
	}
	next := *world
	next.NativeSourceTurn = h
	// Validate the exact permitted header write, not identity/revision of a
	// proposed world. Non-vision queue entries are retained in the same order:
	// waiting human Sort (ProcessMatches) and pending army births (CreatedArmy,
	// CreateUnit) see identical witnesses. Neither end is a BeginTurn entry, so
	// cursor validation cannot lose its transient PlayerBegin exception. Other
	// historical clocks use Generation as an inclusive upper bound.
	if !v.disabled && !visionHeaderAdvance(world.NativeSourceTurn, h, world.Revision, world.EventSequence) {
		// Codec or producer changed something outside the closed delta. Every
		// remaining candidate needs full validation; do not mint a new receipt.
		v.disabled = true
	}
	if v.disabled || v.admitted == nil || v.admitted != world.NativeSourceTurn {
		if err := validateNativeSourceTurn(next, r); err != nil {
			return err
		}
	} else {
		if err := validateSchedulerWriterCandidate(next, r, 0, v.changedViewers|generationDependentSlots(world.NativeSourceTurn)); err != nil {
			return err
		}
	}
	// Publish only the one branch we actually validated, never the caller's
	// proposal State. The original borrowed world remains guarded by the trial.
	world.NativeSourceTurn = h
	v.changedViewers = 0
	v.admitted = h
	return nil
}

// Check both complete header structures by removing exactly the allowed
// differences. Adding a field to either structure does not widen this delta.
func visionHeaderAdvance(old, next *NativeSourceTurnState, revision, sequence int64) bool {
	if old == nil || next == nil || old.Events == nil || next.Events == nil || old.Generation == ^uint64(0) {
		return false
	}
	want := *old
	want.Generation++
	want.EnteredRevision, want.EnteredSequence = revision, sequence
	p := *old.Events
	switch {
	case old.Stage == NativeSourceStageCallback && p.Current != nil && p.Current.Callback == NativeSourceCallbackUnitVision && isVisionEvent(p.Current.Kind) && p.Consumed != ^uint64(0):
		p.Current = nil
		p.Consumed++
		want.Stage = NativeSourceStageDispatch
		want.Actor = p.SelectedActor
	case old.Stage == NativeSourceStageDispatch && p.Current == nil && len(p.Queue) > 0 && isVisionEvent(p.Queue[0].Kind):
		current := p.Queue[0]
		current.Callback = NativeSourceCallbackUnitVision
		current.CallbackOrdinal = 0
		current.CallbackFrameGeneration = want.Generation
		p.Queue = p.Queue[1:]
		p.Current = &current
		want.Stage = NativeSourceStageCallback
		want.Actor = current.Actor
	default:
		return false
	}
	want.Events = next.Events
	return want == *next && reflect.DeepEqual(p, *next.Events)
}
