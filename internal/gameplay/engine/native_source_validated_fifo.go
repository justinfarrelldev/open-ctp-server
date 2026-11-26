package engine

// When these handlers consume Current, they publish the entire world just
// checked by finishSourceEventCandidate, without a subsequent mutation or
// borrowed function (except context polls). The dispatcher keeps the input
// read for one background iteration only. Do not add a handler that publishes
// selected fields, renews a codec after completion, or can yield a policy.
func (s *nativeSourceResolutionSession) validatedFIFOHandler(kind NativeSourceCallbackKind) func() error {
	switch kind {
	case NativeSourceCallbackPeaceMovement:
		return s.runPeaceMovementEvent
	case NativeSourceCallbackWormholeTurn, NativeSourceCallbackPlayerPatience:
		return s.runEarlyPlayerEvent
	case NativeSourceCallbackConsiderNuclearWar, NativeSourceCallbackBeginScheduler, NativeSourceCallbackDirectorReleaseScheduler:
		return s.runBeginSchedulerCallbacks
	case NativeSourceCallbackFinishBegin, NativeSourceCallbackFinishBuildPhase, NativeSourceCallbackStartMovePhase:
		return s.runPhaseTailCallbacks
	case NativeSourceCallbackBeginGovernment:
		return s.runGovernmentBeginEvent
	case NativeSourceCallbackAttemptRevolt:
		return s.runRevoltEvent
	case NativeSourceCallbackBeginArmy:
		return s.runArmyBeginEvent
	case NativeSourceCallbackBeginUnit:
		return s.runUnitBeginEvent
	case NativeSourceCallbackBeginEndGame:
		return s.runLiteralBeginEndGameEvent
	case NativeSourceCallbackBeginAgreements:
		return s.runEmptyLegacyAgreementsEvent
	case NativeSourceCallbackBeginImprovements:
		return s.runNativeSourceImprovements
	case NativeSourceCallbackEntrenchOrder, NativeSourceCallbackEntrenchUnit:
		return s.runNativeSourceEntrench
	case NativeSourceCallbackBeginSupport:
		return s.runSupportEvent
	case NativeSourceCallbackCityBegin:
		return s.runCityBeginEvent
	case NativeSourceCallbackBuildFront:
		return s.runUnfundedOrEmptyBuildFrontEvent
	case NativeSourceCallbackBeginProduction:
		return s.runProductionEvent
	case NativeSourceCallbackCityPreProduction:
		return s.runCityPreProductionEvent
	case NativeSourceCallbackBeginAllCities:
		return s.runAllCitiesEvent
	case NativeSourceCallbackKillTile, NativeSourceCallbackResetMovement:
		return s.runPhysicalEvent
	case NativeSourceCallbackMotivationFearPollution:
		return s.runMotivationsEvent
	case NativeSourceCallbackStrategicDefense:
		return s.runStrategicSelectionEvent
	default:
		return nil
	}
}
