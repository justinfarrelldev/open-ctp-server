package engine

import (
	"reflect"
	"unicode/utf8"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Agreements, Support and standalone strategic selection cannot yield policy
// or enter another handler. A support wonder rolls the trial's RetailRNG,
// never a borrowed source. Enter here only after each handler's own preamble.
func (s *nativeSourceResolutionSession) localEventTrial(writes actorBranches, cloneGuarded func() (*nativeSourceResolutionSession, error)) (*nativeSourceResolutionSession, func() error, error) {
	if trial := s.tryLocalEventSavepoint(writes); trial != nil {
		return trial, nil, nil
	}
	// Do not use callbackTrialWithCopy: these handlers snapshot *before* their
	// original clone, which may poll and has its own denial/codec error order.
	before, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return nil, nil, err
	}
	trial, err := cloneGuarded()
	if err != nil {
		return nil, nil, err
	}
	unchanged := func() error {
		same, err := before.matches(*s.state, s.runtime)
		if err != nil {
			return err
		}
		if !same {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	return trial, unchanged, nil
}

func (s *nativeSourceResolutionSession) tryLocalEventSavepoint(writes actorBranches) *nativeSourceResolutionSession {
	if !s.canUseActorSavepoint() || s.sources.actorWriter.tiles.escaped {
		return nil
	}
	var records actorRecordSet
	if writes&actorNations != 0 {
		// A repaired player ID might select a different nation after the codec.
		for _, p := range s.state.Players {
			if !utf8.ValidString(p.ID) {
				return nil
			}
		}
		records = s.nationRecordSet()
	}
	return s.localRecordTrial(writes, records)
}

// Caller has excluded escaped/borrowed writers and external hooks. A nil
// record set owns every row of the declared writable branches.
func (s *nativeSourceResolutionSession) localRecordTrial(writes actorBranches, records actorRecordSet) *nativeSourceResolutionSession {
	next, ok := s.closedRecordSavepoint(writes, records, readSchedulerSlots)
	if !ok {
		return nil
	}
	// The successful codec savepoint accounts for World. Runtime is a
	// separate guard operand: a matching hash alone does not prove it encodes.
	pinned, err := readOnlyRuntimeForState(next)
	if err != nil || pinned == nil || !rules.SameRuntimeEncodingInput(pinned, s.runtime) {
		return nil
	}
	copyAIObservationTrace(&next, *s.state)
	if !reflect.DeepEqual(next.AIObservationTrace, s.state.AIObservationTrace) {
		return nil
	}
	return &nativeSourceResolutionSession{state: &next, runtime: s.runtime, ctx: s.ctx, actor: s.actor, purpose: s.purpose, processing: true, dispatchAdmission: s.dispatchAdmission}
}
