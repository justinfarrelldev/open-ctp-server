package engine

// AddSettleTargets22 is independent of the existence of settler units. Only an
// ACTUAL known-invalid MapAnalysis rectangle proves GetSettleTargets's early
// empty return. Positive anchors (even zero extents before +10 expansion) and
// missing old bounds are not an empty proof. The selected canonical scheduler
// consumes positive observed scoring cohorts; older selectors remain unchanged.
func (s *nativeSourceResolutionSession) checkSettleTargets() (bool, error) {
	read, err := s.targetCallback(NativeSourceCallbackSettleTargets)
	if err != nil {
		return false, err
	}
	bounds, known, err := readAdmittedEmpireBounds(*s.state, s.actor, read.pinned)
	if err != nil || !known {
		return false, err
	}
	inputs := []NativeSourcePositionGoal{}
	if bounds.Initialized {
		var available bool
		inputs, available, err = s.observedSettleTargets(bounds, read)
		if err != nil || !available {
			return false, err
		}
	}
	candidate := *s.state
	if bounds.Initialized {
		handler := *s
		handler.state = &candidate
		handler.processing = true
		if err := handler.appendSourcePositionGoals(read, inputs); err != nil {
			return false, err
		}
	}
	if err := s.callbackDispatchAdmission().ordinal(&candidate, NativeSourceCallbackExploreTargets); err != nil {
		return false, err
	}
	if err := s.pollContext(); err != nil {
		return false, err
	}
	s.state.NativeSourceTurn = candidate.NativeSourceTurn
	return true, nil
}
