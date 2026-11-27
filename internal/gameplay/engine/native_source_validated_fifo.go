package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Only for the raw dispatcher input. A normalized trial always resolves its
// own reference. Do not carry this read over a mutation or a borrowed call.
type callbackInputRead bool

const callbackNeedsAdmission callbackInputRead = false

func (s *nativeSourceResolutionSession) callbackReaderAfterTurnAdmission(admitted bool) callbackInputRead {
	return callbackInputRead(admitted && s.ctx == context.Background())
}
func (read callbackInputRead) reference(s *nativeSourceResolutionSession, kind NativeSourceCallbackKind) (NativeSourceCallbackReference, error) {
	if read {
		pinned, err := readOnlyRuntimeForState(*s.state)
		if err != nil {
			return NativeSourceCallbackReference{}, err
		}
		if rules.EqualRuntimeRules(pinned, s.runtime) {
			return callbackReferenceForValidatedTurn(*s.state, s.actor, kind, pinned)
		}
	}
	return CurrentNativeSourceCallbackReference(*s.state, s.actor, kind)
}

// A reference from a normalized copy is still compared with the raw world.
// With borrowed polls, that raw world is admitted independently as before.
func (read callbackInputRead) compareOriginal(s *nativeSourceResolutionSession, ref NativeSourceCallbackReference, kind NativeSourceCallbackKind, actor string) error {
	if !read {
		return ValidateNativeSourceCallbackReference(*s.state, ref, kind, actor)
	}
	if s.actor != actor {
		return ErrNativeSourceFrameUnavailable
	}
	actual, err := read.reference(s, kind)
	if err != nil {
		return err
	}
	if actual != ref {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// BeginScheduler may stop at PRIMARY/POST rather than consume Current. Its
// last callback/codec write does not authorize the next iteration's raw read.
func (s *nativeSourceResolutionSession) finishedFIFORead(uninterrupted bool) bool {
	return uninterrupted && s.state.NativeSourceTurn.Events.Current == nil
}

// A narrower set than the admitted handlers: validation alone does not
// detach or writer-normalize the scheduler.
func publishesPrivateSchedulerWriter(kind NativeSourceCallbackKind) bool {
	switch kind {
	case NativeSourceCallbackFinishBegin, NativeSourceCallbackFinishBuildPhase, NativeSourceCallbackStartMovePhase, NativeSourceCallbackBeginArmy, NativeSourceCallbackBeginUnit, NativeSourceCallbackCityBegin, NativeSourceCallbackBuildFront, NativeSourceCallbackKillTile, NativeSourceCallbackResetMovement, NativeSourceCallbackMotivationFearPollution:
		return true
	}
	return false
}

// When these handlers consume Current, they publish the entire world just
// checked by finishSourceEventCandidate, without a subsequent mutation or
// borrowed function (except context polls). The dispatcher keeps the input
// read for one background iteration only. Do not add a handler that publishes
// selected fields, renews a codec after completion, or can yield a policy.
func (s *nativeSourceResolutionSession) runValidatedFIFOHandler(kind NativeSourceCallbackKind, read callbackInputRead, uninterrupted bool, entered *NativeSourceTurnState, fork *phasePolicyFork) (bool, error) {
	switch kind {
	case NativeSourceCallbackPeaceMovement:
		return true, s.runPeaceMovementEvent(read)
	case NativeSourceCallbackWormholeTurn, NativeSourceCallbackPlayerPatience:
		return true, s.runEarlyPlayerEvent(read, entered)
	case NativeSourceCallbackFinishBegin, NativeSourceCallbackFinishBuildPhase, NativeSourceCallbackStartMovePhase:
		return true, s.runPrivateFIFOWith(privatePhaseTails, read, fork)
	case NativeSourceCallbackBeginGovernment:
		return true, s.runGovernmentBeginEvent()
	case NativeSourceCallbackAttemptRevolt:
		return true, s.runRevoltEvent()
	case NativeSourceCallbackBeginArmy:
		return true, s.runArmyBeginEvent(read)
	case NativeSourceCallbackBeginUnit:
		return true, s.runUnitBeginEvent(read)
	case NativeSourceCallbackBeginEndGame:
		return true, s.runLiteralBeginEndGameEvent(read, entered)
	case NativeSourceCallbackBeginAgreements:
		return true, s.runEmptyLegacyAgreementsEvent(read)
	case NativeSourceCallbackBeginImprovements:
		return true, s.runNativeSourceImprovements()
	case NativeSourceCallbackEntrenchOrder, NativeSourceCallbackEntrenchUnit:
		return true, s.runNativeSourceEntrench()
	case NativeSourceCallbackBeginSupport:
		return true, s.runSupportEvent(read)
	case NativeSourceCallbackCityBegin:
		return true, s.runCityBeginEvent(read)
	case NativeSourceCallbackBuildFront:
		return true, s.runUnfundedOrEmptyBuildFrontEvent(read)
	case NativeSourceCallbackBeginProduction:
		return true, s.runProductionEvent(read)
	case NativeSourceCallbackCityPreProduction:
		return true, s.runCityPreProductionEvent(read)
	case NativeSourceCallbackBeginAllCities:
		return true, s.runAllCitiesEvent(read)
	case NativeSourceCallbackKillTile, NativeSourceCallbackResetMovement:
		return true, s.runPhysicalEvent()
	case NativeSourceCallbackMotivationFearPollution:
		return true, s.runMotivationTrial(uninterrupted, read, fork)
	case NativeSourceCallbackStrategicDefense:
		return true, s.runStrategicSelectionEvent(read)
	default:
		return false, nil
	}
}
