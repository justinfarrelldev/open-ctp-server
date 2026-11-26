package engine

import "context"

// Keep the two consecutive FIFO producers in one detached world. Never pull
// a physical move, refuel, factory, foreign event or cancellable dispatcher
// into this transaction. On failure expose just the earlier successful steps,
// as the ordinary dispatcher would.
func (s *nativeSourceResolutionSession) runNativeSourceMovePrefix() error {
	if s.ctx != context.Background() || s.refuelMove.ref.Callback != "" || s.state.NativeSourceTurn.Events.Current.Callback != NativeSourceCallbackMoveOrder {
		return s.runNativeSourceMoveEvent()
	}
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if err = trial.applyMatchedMoveEvent(); err != nil {
		return err
	}
	q := trial.state.NativeSourceTurn.Events.Queue
	if trial.canContinueCallbackRun() && len(q) > 0 && q[0].Kind == NativeSourceEventMoveArmy {
		// Insertion detached all turn branches, and the intermediate event
		// consumption only touched its FIFO. The only other first-step writes
		// clear NativeOrders and set an existing boolean on the owned army.
		prior := *trial.state
		err = beginSourceEventWithClone(trial.state, clonePrivateEventFrontier, trial)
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
