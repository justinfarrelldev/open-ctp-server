package engine

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"reflect"
)

// Only for synchronous handlers that cannot yield an offer or invoke a
// factory, clock, RNG source or observer. The locked writer owns the original
// throughout the body. The savepoint still normalizes and detaches all writes;
// a failed preparation retries the original path (guard encoding errors first).
func (s *nativeSourceResolutionSession) closedActorCallbackTrial(writes actorBranches) (*nativeSourceResolutionSession, func() error, error) {
	return s.closedRecordHandlerTrial(writes, s.nationRecordSet())
}

// These handler call sites only compute locally or enqueue work; they cannot
// dispatch a nested body. Strip the trial's source capabilities so an ordinary
// policy hook, verifier, clock or RNG cannot run under the closed guard.
func (s *nativeSourceResolutionSession) closedRecordHandlerTrial(writes actorBranches, records actorRecordSet) (*nativeSourceResolutionSession, func() error, error) {
	if err := s.checkRoots(); err != nil {
		return nil, nil, err
	}
	trace := s.state.AIObservationTrace
	// The physical recorder's scope is immutable command lineage; the mutable
	// fact and both membership maps are detached by copyAIObservationTrace.
	if trace == nil || trace.nativeReplyDate == nil && trace.nuclearExecution == nil {
		if next, ok := s.actorRecordSavepoint(writes, records); ok {
			copyAIObservationTrace(&next, *s.state)
			actual, err := runtimeRulesForState(next)
			if err == nil && actual != nil && rules.EqualRuntimeRules(actual, s.runtime) && reflect.DeepEqual(next.AIObservationTrace, trace) {
				trial := *s
				trial.state, trial.runtime = &next, actual
				trial.sources = Sources{}
				trial.revokeTileReadLease()
				return &trial, s.check, nil
			}
		}
	}
	return s.recordCallbackTrial(writes, records)
}
