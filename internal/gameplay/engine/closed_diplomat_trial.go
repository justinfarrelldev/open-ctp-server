package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Motivation (and its immediate strategic selector), closed Start and the
// deferred BeginScheduler item compute locally. Their insertions queue work
// without entering a nested dispatcher; no external policy, RNG or clock can
// observe this savepoint. The caller still admits each actual source frontier.
func (s *nativeSourceResolutionSession) closedDiplomatTrial(writes actorBranches, fork *phasePolicyFork) *nativeSourceResolutionSession {
	if !s.canUseActorSavepoint() || s.sources.actorWriter.tiles.escaped || fork != nil && fork.fixed {
		return nil
	}
	trace := s.state.AIObservationTrace
	if trace != nil && trace.physicalRecorder != nil {
		return nil
	}
	next, ok := s.closedRecordSavepoint(writes, nil, readSchedulerSlots)
	if !ok {
		return nil
	}
	actual, err := readOnlyRuntimeForState(next)
	if err != nil || actual == nil || !rules.SameRuntimeEncodingInput(actual, s.runtime) {
		return nil
	}
	copyAIObservationTrace(&next, *s.state)
	if !reflect.DeepEqual(next.AIObservationTrace, trace) {
		return nil
	}
	// A record savepoint does not certify the phase-policy remainder. Nor does
	// this callback own the caller's command, factory or private execution roots.
	if fork != nil {
		*fork = phasePolicyFork{}
	}
	return &nativeSourceResolutionSession{state: &next, runtime: actual, ctx: context.Background(), actor: s.actor, purpose: s.purpose, processing: true, dispatchAdmission: s.dispatchAdmission}
}
