package engine

import "unicode/utf8"

// Governor's ordinary queue, garrison and population loops write only the
// actor's city records, its nation cursor, FIFO completion and (for a human)
// production notifications. Notifications use the normal detached codec. MakeRoom can
// invoke physical movement at a full stack: take the ordinary world there.
func (s *nativeSourceResolutionSession) copyGovernorFields(state State) (State, error) {
	if !s.canUseActorSavepoint() {
		return copyOwnedStateFields(state)
	}
	player, ok := playerByIDValue(state, s.actor)
	if !ok || !utf8.ValidString(player.NationID) {
		return copyOwnedStateFields(state)
	}
	records := actorRecordSet{
		actorCities:  cityRecordIndices(state.Cities, s.actor),
		actorNations: nationRecordIndices(state.Nations, player.NationID),
	}
	next, err := s.sources.actorWriter.savepointRecords(state, actorCities|actorNations, records)
	if err != nil {
		return copyOwnedStateFields(state)
	}
	// The body resolves cities by ID. Never lend a foreign record when a
	// duplicate ID could make that lookup ambiguous after codec normalization.
	seen := make(map[string]bool, len(next.Cities))
	for _, city := range next.Cities {
		if seen[city.ID] {
			return copyOwnedStateFields(state)
		}
		seen[city.ID] = true
		if player.Controller == ControllerAI && len(next.Units) >= maxArmySize && city.OwnerID == s.actor && nativeSourceUnitWaitsForStack(next, city, s.runtime) {
			return copyOwnedStateFields(state)
		}
	}
	return next, nil
}
