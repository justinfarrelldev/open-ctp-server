package engine

// Keep the two consecutive FIFO producers in one detached world. Never pull
// a physical move, refuel, factory, foreign event or cancellable dispatcher
// into this transaction. On failure expose just the earlier successful steps,
// as the ordinary dispatcher would.
func (s *nativeSourceResolutionSession) runNativeSourceMovePrefix(uninterrupted bool) error {
	if !uninterrupted || s.refuelMove.ref.Callback != "" || s.state.NativeSourceTurn.Events.Current.Callback != NativeSourceCallbackMoveOrder {
		return s.runNativeSourceMoveEvent()
	}
	trial, check, err := s.actorCallbackTrial(actorArmies)
	if err != nil {
		return err
	}
	return s.applyMovePrefix(trial, check)
}

func (s *nativeSourceResolutionSession) runOwnedMovePrefix(uninterrupted bool) error {
	if uninterrupted {
		if trial := s.forkSchedulerSuccessor(moveOrderWrites); trial != nil {
			return s.applyMovePrefix(trial, s.check)
		}
	}
	return s.runNativeSourceMovePrefix(uninterrupted)
}

func (s *nativeSourceResolutionSession) applyMovePrefix(trial *nativeSourceResolutionSession, check func() error) error {
	var err error
	if err = trial.applyMatchedMoveEvent(); err != nil {
		return err
	}
	q := trial.state.NativeSourceTurn.Events.Queue
	if trial.canContinueCallbackRun() && len(q) > 0 && q[0].Kind == NativeSourceEventMoveArmy {
		// Insertion produced a private writer image, and the intermediate event
		// consumption only touched its FIFO. The only other first-step writes
		// clear NativeOrders and set an existing boolean on the owned army.
		prior := *trial.state
		err = trial.beginJustFinishedPrivateEvent()
		if err == nil {
			prior = *trial.state // entered MoveArmy; its handler has not published yet
			err = trial.renewOwnedSourceTurn()
		}
		if err == nil {
			err = trial.applyMatchedMoveEvent()
		}
		if err != nil {
			if changed := check(); changed != nil {
				return changed
			}
			*s.state = prior
			return err
		}
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
