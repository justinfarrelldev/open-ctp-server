package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Local to adjacent dispatcher iterations. Only callers that published the
// entire terminally validated trial, with no further world write, may offer
// its read. A scheduler writer (or an equal queue head) is not an admission.
// Never put this in a prefix, a callback session, or a factory continuation.
type lockedFIFOCompletion struct {
	owner   *closedDispatchAdmission
	turn    *NativeSourceTurnState
	runtime *rules.RuntimeRules
}

func (a *closedDispatchAdmission) afterPublishedFIFO(next NativeSourceEventKind) lockedFIFOCompletion {
	if !a.ownsSlotRead() {
		return lockedFIFOCompletion{}
	}
	s := a.session
	h := s.state.NativeSourceTurn
	f := h.Events
	if h.Stage != NativeSourceStageDispatch || f.Current != nil || f.Pause != "" || len(f.Queue) == 0 || f.Queue[0].Kind != next || f.Queue[0].Actor != s.actor {
		return lockedFIFOCompletion{}
	}
	return lockedFIFOCompletion{owner: a, turn: h, runtime: s.runtime}
}

// Identity can only revoke a publication. Entry still pins the world's
// actual rules, checks its actor cursor and validates the changed candidate.
func (c *lockedFIFOCompletion) take(next *closedDispatchAdmission, world *State) bool {
	prior := *c
	*c = lockedFIFOCompletion{}
	if prior.owner == nil || next == nil || prior.owner.session != next.session || prior.owner.slotRoot != world {
		return false
	}
	return prior.owner.ownsSlotRead() && prior.turn == world.NativeSourceTurn && prior.runtime == next.session.runtime
}
