package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// Only for synchronous handlers that cannot yield an offer or invoke a
// factory, clock, RNG source or observer. The locked writer owns the original
// throughout the body. The savepoint still normalizes and detaches all writes;
// a failed preparation retries the original path (guard encoding errors first).
func (s *nativeSourceResolutionSession) closedActorCallbackTrial(writes actorBranches) (*nativeSourceResolutionSession, func() error, error) {
	if s != nil && s.state != nil && s.state.AIObservationTrace == nil {
		if next, ok := s.actorRecordSavepoint(writes, s.nationRecordSet()); ok {
			actual, err := runtimeRulesForState(next)
			if err == nil && actual != nil && rules.EqualRuntimeRules(actual, s.runtime) {
				trial := *s
				trial.state, trial.runtime = &next, actual
				return &trial, s.check, nil
			}
		}
	}
	return s.recordCallbackTrial(writes, s.nationRecordSet())
}
