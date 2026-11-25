package engine

// Retire the real last-member army agent in its OWN scheduler, while keeping
// the attacking KillUnit callback's actor/clock untouched. Unjoined old work
// stays UNKNOWN. No load/query/live-roster census constructs missing agents.
func (s *nativeSourceResolutionSession) prepareNativeCombatAgentRetirement(unit Unit) (func() error, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	ref, err := CurrentNativeSourceCallbackReference(*s.state, s.actor, NativeSourceCallbackCombatKill)
	if err != nil {
		return nil, err
	}
	if err = ValidateNativeSourceCallbackReference(*s.state, ref, ref.Callback, s.actor); err != nil {
		return nil, err
	}
	if !s.processing || s.combat == nil || ref.SubjectID != unit.ID {
		return nil, ErrNativeSourceFrameUnavailable
	}
	army, known := armyByID(s.state, unit.ArmyID)
	if !known {
		return nil, ErrNativePhysicalOrderUnknown
	}
	// Partial army losses need their own source cache/order transition. Do not
	// mislabel that family as last-member agent destruction.
	if len(army.UnitIDs) != 1 || army.UnitIDs[0] != unit.ID {
		return nil, nil
	}
	owner, known := playerByIDValue(*s.state, unit.OwnerID)
	h := s.state.NativeSourceTurn
	if !known || owner.NativeIndex == nil || h.Scheduler == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	index := *owner.NativeIndex
	if index < 0 || index >= len(h.Scheduler.Slots) {
		return nil, ErrNativeSourceFrameUnavailable
	}
	w := cloneNativeSourceSchedulerWork(h.Scheduler.Slots[index].Work)
	if w == nil {
		return nil, nil
	}
	if err := s.validateCombatRetirementWork(owner, w, ref); err != nil {
		return nil, err
	}
	cursor, err := nativeParticipantCursorFor(*s.state, unit.OwnerID, s.runtime)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return nil, ErrNativeSourceFrameUnavailable
	}
	found, newborn := -1, false
	for i, squad := range w.Squads {
		if squad.ID == army.ID {
			found = i
		}
	}
	for i, squad := range w.NewSquads {
		if squad.ID == army.ID {
			if found >= 0 {
				return nil, ErrNativeSourceFrameUnavailable
			}
			found, newborn = i, true
		}
	}
	birthIndex := found
	if newborn {
		birthIndex += len(w.Squads)
	}
	if found < 0 || birthIndex >= len(w.SquadBirths) {
		return nil, ErrNativeSourceTurnCallbacksUnavailable
	}
	squad := w.Squads
	if newborn {
		squad = w.NewSquads
	}
	if len(squad[found].Agents) != 1 || squad[found].Agents[0].ID != army.ID || squad[found].Agents[0].Dead {
		return nil, ErrNativeSourceFrameUnavailable
	}
	for _, old := range w.AgentDeaths {
		if old.ArmyID == army.ID {
			return nil, ErrNativeSourceFrameUnavailable
		}
	}
	round, invocation := *cursor.SourceRound, cursor.Invocation
	death := NativeSourceAgentDeath{ArmyID: army.ID, UnitID: unit.ID, Callback: ref, Birth: w.SquadBirths[birthIndex], OwnerRound: &round, OwnerInvocation: &invocation}
	death.Birth.Callback = copyMapValue(death.Birth.Callback)
	return func() error {
		if _, alive := armyByID(s.state, death.ArmyID); alive {
			return ErrNativeSourceFrameUnavailable
		}
		if _, alive := unitByID(*s.state, death.UnitID); alive {
			return ErrNativeSourceFrameUnavailable
		}
		if newborn {
			w.NewSquads[found].Agents[0].Dead = true
		} else {
			w.Squads[found].Agents[0].Dead = true
		}
		w.AgentDeaths = append(w.AgentDeaths, death)
		s.state.NativeSourceTurn.Scheduler.Slots[index].Work = w
		return nil
	}, nil
}

// Retained bids are not commitments. Only the casualty owner's replayed
// allocation can prove that traversal exhausted them without executing a task.
func (s *nativeSourceResolutionSession) validateCombatRetirementWork(owner Player, w *NativeSourceSchedulerWork, kill NativeSourceCallbackReference) error {
	if w.CommittedAgents != 0 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	p := w.Matching
	if p != nil && p.NoMatch {
		if owner.Controller != ControllerAI || p.Human || p.Batch != nil || p.Callback.FrameGeneration >= kill.FrameGeneration || p.Callback.EventSerial >= kill.EventSerial || w.Sort != nil && w.Sort.Callback.FrameGeneration > p.Callback.FrameGeneration {
			return ErrNativeSourceFrameUnavailable
		}
		if len(w.Matches) != 0 && owner.ID == s.actor && (!s.strategicComplete || s.command == nil || s.command.ID != NativeStrategicOpportunityCommandID(p.Callback)) {
			return ErrNativeSourceTurnCallbacksUnavailable
		}
	} else if len(w.Matches) != 0 || p != nil && !p.Human && !nativeSourceMatchingRetired(w) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return validateNativeSourceMatchingWork(*s.state, owner.ID, w, s.runtime)
}
