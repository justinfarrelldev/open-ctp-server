package engine

func validateNativeStarvationEvent(s State, e NativeSourceEvent) error {
	c, ok := cityByID(s, e.SubjectID)
	if !ok || c.OwnerID != e.Actor || c.NativeEconomy == nil || c.NativeEconomy.TurnState == nil || c.Population < 1 {
		return ErrNativeSourceFrameUnavailable
	}
	p := c.NativeEconomy.TurnState
	ref := p.LastBegin
	if ref == nil || p.StarvationSerial != e.Serial || ref.EventSerial >= e.Serial || ref.PlayerRound != e.PlayerRound || ref.FrameTurn != e.Turn || ref.Actor != e.Actor {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}

// KillPop is a separate tail: the current city's income and BuildFront finish
// before removing the citizen or destroying the final city and its routes.
func (s *nativeSourceResolutionSession) runNativeStarvationEvent() error {
	trial, check, err := s.ownedCallbackTrial()
	if err != nil {
		return err
	}
	if !trial.processing {
		return ErrNativeSourceFrameUnavailable
	}
	if _, err := CurrentNativeSourceCallbackReference(*trial.state, trial.actor, NativeSourceCallbackKillPop); err != nil {
		return err
	}
	e := *trial.state.NativeSourceTurn.Events.Current
	if err := validateNativeStarvationEvent(*trial.state, e); err != nil {
		return err
	}
	c, _ := cityByID(*trial.state, e.SubjectID)
	old := c.Population
	c.Population--
	trimNativePopulationSpecialists(c)
	if c.Specialists["POP_SLAVE"] == 0 && c.NativeEconomy.Slavery != nil && c.NativeEconomy.Slavery.Origins != 0 {
		clearNativeSlaveOriginsIfEmpty(c)
	}
	recordAICityPopulation(trial.state, *c, old)
	if c.Population == 0 {
		err = destroyNativeCityInTrial(trial.ctx, trial.state, c.ID, trial.runtime)
	} else {
		err = trial.adjustOrCollectMakePopCity(c.ID, old)
		c.NativeEconomy.TurnState.StarvationSerial = 0
	}
	if err != nil {
		return err
	}
	if err = trial.finishCurrentSourceEvent(); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	*s.state = *trial.state
	return nil
}
