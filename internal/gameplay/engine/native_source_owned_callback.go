package engine

import (
	"context"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Own the callback's complete world/rules BEFORE the first borrowed Err call.
// The returned check does not admit a callback/body; it only rejects changed
// original roots after the real handler has done its normal source validation.
// No world-dependent permission or completion is cached by this helper.
func (s *nativeSourceResolutionSession) ownedCallbackTrial() (*nativeSourceResolutionSession, func() error, error) {
	return s.callbackTrialWithRules(runtimeRulesForState)
}

func (s *nativeSourceResolutionSession) callbackTrialWithRules(load func(State) (*rules.RuntimeRules, error)) (*nativeSourceResolutionSession, func() error, error) {
	s.revokeTileReadLease()
	return s.callbackTrialWithCopy(load, copyOwnedStateFields)
}

func (s *nativeSourceResolutionSession) callbackTrialWithCopy(load func(State) (*rules.RuntimeRules, error), fields func(State) (State, error)) (*nativeSourceResolutionSession, func() error, error) {
	if err := s.checkRoots(); err != nil {
		return nil, nil, err
	}
	if s.state.NativePhysicalOrderError != nil {
		return nil, nil, s.state.NativePhysicalOrderError
	}
	if s.state.AIObservationTrace != nil && s.state.AIObservationTrace.nuclearExecution != nil {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	baseline, err := captureGuardedWorld(*s.state, s.runtime)
	if err != nil {
		return nil, nil, err
	}
	traceBefore := State{}
	copyAIObservationTrace(&traceBefore, *s.state)
	actor := s.actor
	owned, actual, err := s.copyCallbackInputs(load, fields)
	if err != nil {
		return nil, nil, err
	}
	trial := *s
	trial.state, trial.runtime = owned, actual
	trial.bindTileReadLease(trial.tileReadLease)
	if err = s.check(); err != nil {
		return nil, nil, err
	}
	check := func() error {
		if err := s.pollContext(); err != nil {
			return err
		}
		if err := s.checkRoots(); err != nil {
			return err
		}
		same, err := baseline.matches(*s.state, s.runtime)
		if err != nil {
			return err
		}
		if actor != s.actor || !same || !rules.EqualRuntimeRules(actual, s.runtime) || !reflect.DeepEqual(traceBefore.AIObservationTrace, s.state.AIObservationTrace) || s.state.NativePhysicalOrderError != nil {
			return ErrNativeSourceFrameUnavailable
		}
		return nil
	}
	return &trial, check, nil
}

func (s *nativeSourceResolutionSession) copyCallbackInputs(load func(State) (*rules.RuntimeRules, error), fields func(State) (State, error)) (*State, *rules.RuntimeRules, error) {
	owned, err := fields(*s.state)
	if err != nil {
		return nil, nil, err
	}
	copyAIObservationTrace(&owned, *s.state)
	actual, err := load(owned)
	if err != nil {
		return nil, nil, err
	}
	if actual == nil || !rules.EqualRuntimeRules(actual, s.runtime) {
		return nil, nil, ErrNativeSourceFrameUnavailable
	}
	return &owned, actual, nil
}

// Selected by the handler, never by a decoded event. Only these four bodies
// can execute between the copy and publication. They do not call a factory,
// consume an ID/clock/RNG source, or retain the trial. Queue insertion during
// processing enqueues only; it cannot enter the nested dispatcher.
type privateFIFOBody uint8

const (
	privateVision privateFIFOBody = iota + 1
	privatePhaseTails
	privateCityBegin
	privateBuildFront
)

func (s *nativeSourceResolutionSession) runPrivateFIFO(body privateFIFOBody, read callbackInputRead) error {
	return s.runPrivateFIFOWith(body, read, nil)
}

func (s *nativeSourceResolutionSession) runPrivateFIFOWith(body privateFIFOBody, read callbackInputRead, fork *phasePolicyFork) error {
	if err := s.checkRoots(); err != nil {
		return err
	}
	load := runtimeRulesForState
	var phaseRef NativeSourceCallbackReference
	var phaseErr error
	var phaseScheduler *phaseTailSchedulerRead
	if body == privatePhaseTails {
		// Bind the raw reference before normalization or a borrowed Err call.
		if s.callbackDispatchAdmission().ownsSlotRead() && slotCertificateEligible(*s.state) {
			phaseScheduler = &phaseTailSchedulerRead{}
		}
		phaseRef, phaseErr = s.enteredPhaseTailReference(read)
		load = readOnlyRuntimeForState
	} else {
		fork = nil
	}
	fork = s.usablePhasePolicyFork(fork)
	fields := fork.copyFields
	// Vision, city accounting and phase tails cannot mutate physical tiles.
	// BuildFront may complete map-wide wonder effects and retains materialization.
	if body != privateBuildFront {
		fields = func(state State) (State, error) {
			if !s.canUseActorSavepoint() {
				return fork.copyFields(state)
			}
			if fork == nil {
				return s.copyTileReadFields(state)
			}
			next, err := s.copyTileFields(state, nil, copyOwnedStateFields)
			fork.fixed, fork.publishedCopy = false, false
			if err == nil && s.tileReadLease.matches(&s.sources.actorWriter.tiles, next.Tiles) && samePhasePolicyRemainder(state, next) {
				fork.fixed, fork.publishedCopy = true, true
			}
			return next, err
		}
	}
	var trial *nativeSourceResolutionSession
	var unchanged func() error
	trace := s.state.AIObservationTrace
	// Active body scopes contain execution-only pointers, not detached wire fields.
	inactiveTrace := trace == nil || trace.nuclearExecution == nil && trace.physicalRecorder == nil && trace.nativeReplyDate == nil
	if s.ctx == context.Background() && s.processing && inactiveTrace && s.state.NativePhysicalOrderError == nil {
		// A successful codec copy implies the typed world encodes. The effective
		// runtime must equal the graph compiled from its normalized pin. On any
		// failure repeat guarded ingress: snapshot marshal errors come first there.
		owned, actual, err := s.copyCallbackInputs(load, s.privateFIFOFields(body, fork, fields))
		if err == nil && reflect.DeepEqual(owned.AIObservationTrace, s.state.AIObservationTrace) {
			// Construct a session without borrowed sources or private execution roots.
			// The original is consulted only for raw city callback reference admission.
			trial = &nativeSourceResolutionSession{state: owned, runtime: actual, ctx: context.Background(), actor: s.actor, purpose: s.purpose, processing: true, dispatchAdmission: s.dispatchAdmission}
		}
	}
	if trial == nil {
		var err error
		trial, unchanged, err = s.callbackTrialWithCopy(load, fields)
		if err != nil {
			return err
		}
	}
	var err error
	switch body {
	case privateVision:
		if !s.processing {
			return ErrNativeSourceFrameUnavailable
		}
		err = trial.runVisionInTrial()
	case privatePhaseTails:
		err = trial.runPhaseTailsInTrial(phaseRef, phaseErr, phaseScheduler)
	case privateCityBegin:
		err = s.cityBeginInTrial(trial, read)
	case privateBuildFront:
		err = s.buildFrontInTrial(trial, read)
	default:
		return ErrNativeSourceFrameUnavailable
	}
	if err != nil {
		return err
	}
	if unchanged != nil {
		if err := unchanged(); err != nil {
			return err
		}
	}
	*s.state = *trial.state
	return nil
}

// Select a record savepoint only for bodies with a closed write set. Do
// not change the ordinary guarded copy used to retry a failed preparation.
func (s *nativeSourceResolutionSession) privateFIFOFields(body privateFIFOBody, fork *phasePolicyFork, ordinary func(State) (State, error)) func(State) (State, error) {
	var writes actorBranches
	switch body {
	case privateVision:
		// The contiguous run can write both foreign unit and city sight.
		writes = actorCities | actorUnits
	case privatePhaseTails:
		// Only the event frontier changes.
	default:
		return ordinary
	}
	if !s.canUseActorSavepoint() || s.sources.actorWriter.tiles.escaped {
		return ordinary
	}
	return func(state State) (State, error) {
		if next, ok := s.closedRecordSavepoint(writes, nil, readSchedulerSlots); ok {
			// Record ownership does not certify a subsequent phase-policy copy.
			if fork != nil {
				*fork = phasePolicyFork{}
			}
			return next, nil
		}
		return ordinary(state)
	}
}

// A private batch yields back to runInline at any stop boundary. This is not
// permission to enter the next event; actual entry and validation still run.
func (s *nativeSourceResolutionSession) canContinueCallbackRun() bool {
	p := s.state.NativeSourceTurn.Events
	return s.purpose != nativeParticipantConstructCity && p.SelectedActor == s.actor && p.Pause == "" && !NativeSourceProposalWaiting(*s.state, s.actor)
}

// Inside an already guarded world, reapply ownership/codec normalization to
// the written turn branch. Only use for handlers whose other writes cannot
// change any representation or trigger a codec error (e.g. vision bits).
func (s *nativeSourceResolutionSession) renewOwnedSourceTurn() error {
	turn, err := copyOwnedSourceTurnFields(s.state.NativeSourceTurn)
	if err == nil {
		s.state.NativeSourceTurn = turn
	}
	return err
}

func (trial *nativeSourceResolutionSession) renewOwnedDiplomacy() error {
	if trial.state.NativeDiplomacy == nil {
		return nil
	}
	v, err := ownedStateCopier.CopyReflect(reflect.ValueOf(trial.state.NativeDiplomacy))
	if err == nil {
		trial.state.NativeDiplomacy = v.Interface().(*NativeDiplomacyState)
	}
	return err
}
