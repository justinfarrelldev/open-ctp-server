package engine

import (
	"context"
)

// Drain the held scheduler event and its actual ProcessMatches FIFO successor.
// Factory calls and physical execution stay outside this owned world. Return
// the last separately publishable state even if later entry or matching fails.
func (s *nativeSourceResolutionSession) runSchedulerMatchingPrefix(read callbackInputRead) (*nativeMatchingDispatch, error) {
	uninterrupted := s != nil && s.ctx == context.Background()
	ref, err := s.beginSchedulerReference(read)
	if err != nil {
		return nil, err
	}
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return nil, err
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
		err = trial.beginPrivateWriterSuccessor()
		if err == nil {
			entered := *trial.state
			err = trial.renewOwnedSourceTurn()
			if err == nil {
				err = trial.renewOwnedDiplomacy()
			}
			if err == nil {
				decision, err = trial.runMatchingPrefixInTrial()
			}
			if err != nil {
				*trial.state = entered
			}
		}
	}
	if changed := check(); changed != nil {
		return nil, changed
	}
	*s.state = *trial.state
	if err == nil {
		s.clearOnlyPrepared = trial.clearOnlyPrepared
	}
	return decision, err
}
