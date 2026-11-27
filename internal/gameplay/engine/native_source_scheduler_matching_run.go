package engine

// Drain the held scheduler event and its actual ProcessMatches FIFO successor.
// Factory calls and physical execution stay outside this owned world. Return
// the last separately publishable state even if later entry or matching fails.
func (s *nativeSourceResolutionSession) runSchedulerMatchingPrefix(read callbackInputRead, uninterrupted bool) (*nativeMatchingDispatch, error) {
	ref, err := s.beginSchedulerReference(read)
	if err != nil {
		return nil, err
	}
	return s.runBoundSchedulerPrefix(ref, uninterrupted, nil)
}

// Only the Director producer followed by its actual BeginScheduler entry.
// Bind the raw reference before applying any branch codec, as at ingress.
func (s *nativeSourceResolutionSession) runSchedulerAfterDirector(read callbackInputRead) (*nativeMatchingDispatch, error) {
	ref, err := s.beginSchedulerReference(read)
	if err != nil {
		return nil, err
	}
	return s.runBoundSchedulerPrefix(ref, true, s.forkSchedulerSuccessor(beginSchedulerWrites))
}

func (s *nativeSourceResolutionSession) runBoundSchedulerPrefix(ref NativeSourceCallbackReference, uninterrupted bool, trial *nativeSourceResolutionSession) (*nativeMatchingDispatch, error) {
	var err error
	check := s.check
	if trial == nil {
		trial, check, err = s.ownedCallbackTrial()
		if err != nil {
			return nil, err
		}
	}
	var producer *schedulerProducerFrontier
	if uninterrupted && s.callbackDispatchAdmission().active() {
		producer = newSchedulerProducerFrontier(s.ctx, trial)
	}
	trial.dispatchAdmission = nil
	if producer != nil {
		trial.dispatchAdmission = &closedDispatchAdmission{session: trial, producer: producer}
	}
	if err = trial.runBeginSchedulerInTrial(ref); err != nil {
		return nil, err
	}
	var decision *nativeMatchingDispatch
	p := trial.state.NativeSourceTurn.Events
	if uninterrupted && trial.canContinueCallbackRun() && p.Current == nil && len(p.Queue) > 0 && p.Queue[0].Kind == NativeSourceEventProcessMatches {
		// Entry is atomic. Preserve its writer image on handler failure. Matching
		// writes only to the renewed turn; scheduler POST may also have stamped
		// the negotiations traversal. Renew both at the former world codec boundary.
		if producer != nil {
			err = producer.beginProcessMatches()
		} else {
			err = trial.beginPrivateWriterSuccessor()
		}
		if err == nil {
			entered := *trial.state
			err = trial.renewOwnedSourceTurn()
			if err == nil {
				err = trial.renewSchedulerProducerDiplomacy()
			}
			if err == nil {
				trial.dispatchAdmission = nil
				decision, err = trial.runMatchingPrefixAfterProducer(producer)
			}
			if err != nil {
				*trial.state = entered
			}
		}
	}
	trial.dispatchAdmission = nil
	if changed := check(); changed != nil {
		return nil, changed
	}
	*s.state = *trial.state
	if err == nil {
		s.clearOnlyPrepared = trial.clearOnlyPrepared
	}
	return decision, err
}
