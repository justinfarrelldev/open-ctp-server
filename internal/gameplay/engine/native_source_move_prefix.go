package engine

import "context"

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

func (s *nativeSourceResolutionSession) runMovePrefixAfterTask(uninterrupted bool, codec *NativeSourceSchedulerState) error {
	if uninterrupted {
		if trial := s.forkSchedulerSuccessorWithMoveCodec(moveOrderWrites, codec); trial != nil {
			return s.applyMovePrefix(trial, s.check)
		}
		if codec != nil {
			trial, check, err := s.moveOrderCallbackTrial(codec)
			if err != nil {
				return err
			}
			return s.applyMovePrefix(trial, check)
		}
	}
	return s.runNativeSourceMovePrefix(uninterrupted)
}

func (s *nativeSourceResolutionSession) applyMovePrefix(trial *nativeSourceResolutionSession, check func() error) error {
	codec := trial.state.NativeSourceTurn.Scheduler
	err := trial.applyMatchedMoveEvent()
	if err != nil {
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
			player, _ := playerByIDValue(prior, trial.actor)
			b := matchedMoveRecordWriter{selected: *player.NativeIndex, input: s.state.NativeSourceTurn.Scheduler, codec: codec, writer: prior.NativeSourceTurn.Scheduler}
			if b.renew(trial) {
				err = trial.applyMatchedMoveEventWithWriter(b.writeTurn)
			} else if err = trial.renewOwnedSourceTurn(); err == nil {
				err = trial.applyMatchedMoveEvent()
			}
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

// A recorded command still takes the world/rules/trace mutation guard. Only
// its field copier changes: the task already owns codec images of the idle
// slots; the selected slot and every non-scheduler field take the usual fork.
func (s *nativeSourceResolutionSession) moveOrderCallbackTrial(codec *NativeSourceSchedulerState) (*nativeSourceResolutionSession, func() error, error) {
	if codec == nil || s.ctx != context.Background() {
		return s.actorCallbackTrial(actorArmies)
	}
	return s.callbackTrialWithCopy(runtimeRulesForState, func(state State) (State, error) {
		player, ok := playerByIDValue(state, s.actor)
		if ok && player.NativeIndex != nil {
			nextTurn, err := copySelectedSchedulerSlot(state.NativeSourceTurn, codec, *player.NativeIndex)
			if err == nil {
				rest := state
				rest.NativeSourceTurn = nil
				next, err := s.copyActorCallbackFields(rest, actorArmies)
				if err == nil {
					next.NativeSourceTurn = nextTurn
					return next, nil
				}
			}
		}
		// Restore whole-world codec error ordering if either projected copy failed.
		return s.copyActorCallbackFields(state, actorArmies)
	})
}
