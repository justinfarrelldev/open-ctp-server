package engine

import "unicode/utf8"

// A noncanonical selector may resolve to a different record after the codec.
// Own the complete candidate set instead of inferring its normalized identity.
func nationRecordIndices(records []Nation, id string) []int {
	var indices []int
	for i, n := range records {
		if !utf8.ValidString(id) || n.ID == id || !utf8.ValidString(n.ID) {
			indices = append(indices, i)
		}
	}
	return indices
}
func cityRecordIndices(records []City, actor string) []int {
	var indices []int
	for i, c := range records {
		if !utf8.ValidString(actor) || c.OwnerID == actor || !utf8.ValidString(c.OwnerID) {
			indices = append(indices, i)
		}
	}
	return indices
}
func unitRecordIndices(records []Unit, id string) []int {
	var indices []int
	for i, u := range records {
		if !utf8.ValidString(id) || u.ID == id || !utf8.ValidString(u.ID) {
			indices = append(indices, i)
		}
	}
	return indices
}

func (s *nativeSourceResolutionSession) nationRecordSet() actorRecordSet {
	// The callback resolves through Players after normalization. Noncanonical
	// selectors keep whole-nation ownership instead of guessing that lookup.
	player, ok := playerByIDValue(*s.state, s.actor)
	if !ok || !utf8.ValidString(player.NationID) {
		return nil
	}
	return actorRecordSet{actorNations: nationRecordIndices(s.state.Nations, player.NationID)}
}

func (s *nativeSourceResolutionSession) cloneActorRecordTrial(writes actorBranches, records actorRecordSet) (*nativeSourceResolutionSession, error) {
	if next, ok := s.actorRecordSavepoint(writes, records); ok {
		copyAIObservationTrace(&next, *s.state)
		return s.trialWithState(next), nil
	}
	return s.cloneTrial()
}

// recordCallbackTrial retains the ordinary guard/error/publication chronology.
// Only the producer's declared world write set changes ownership preparation.
func (s *nativeSourceResolutionSession) recordCallbackTrial(writes actorBranches, records actorRecordSet) (*nativeSourceResolutionSession, func() error, error) {
	return s.callbackTrialWithCopy(runtimeRulesForState, func(state State) (State, error) {
		return s.copyActorRecordCallbackFields(state, writes, records)
	})
}

func (s *nativeSourceResolutionSession) copyActorRecordCallbackFields(state State, writes actorBranches, records actorRecordSet) (State, error) {
	if s.canUseActorSavepoint() {
		next, lease, err := s.sources.actorWriter.recordSavepoint(state, writes, records, s.tileReadLease)
		s.bindTileReadLease(lease)
		if err == nil {
			return next, nil
		}
	}
	s.revokeTileReadLease()
	return copyOwnedStateFields(state)
}

func (s *nativeSourceResolutionSession) cityRecordSet() actorRecordSet {
	h := s.state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.Current == nil {
		return nil
	}
	// Own every possible subject before the body admits its owner and serial.
	id := h.Events.Current.SubjectID
	var indices []int
	for i, city := range s.state.Cities {
		if !utf8.ValidString(id) || !utf8.ValidString(s.actor) || city.ID == id || city.OwnerID == s.actor || !utf8.ValidString(city.ID) || !utf8.ValidString(city.OwnerID) {
			indices = append(indices, i)
		}
	}
	return actorRecordSet{actorCities: indices}
}
