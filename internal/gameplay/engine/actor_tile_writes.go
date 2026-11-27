package engine

import "unicode/utf8"

// Physical reset can retire units (including cargo/traders), but cannot move
// them to a new cell. KillTile touches its named cell. Own the entire possible
// footprint BEFORE body admission; malformed identities retain full ownership.
func physicalEventTileIndices(state State) ([]int, bool) {
	h := state.NativeSourceTurn
	if h == nil || h.Events == nil || h.Events.Current == nil {
		return nil, false
	}
	event := h.Events.Current
	wanted := make(map[string]bool)
	switch event.Kind {
	case NativeSourceEventKillTile:
		wanted[event.SubjectID] = true
	case NativeSourceEventResetMovement:
		for _, unit := range state.Units {
			for _, id := range []string{unit.TileID, unit.ReentryTileID} {
				if id != "" {
					wanted[id] = true
				}
			}
			if unit.NativeTraderPosition != nil {
				wanted[unit.NativeTraderPosition.TileID] = true
			}
		}
	default:
		return nil, false
	}
	seen := make(map[string]bool, len(state.Tiles))
	var indices []int
	for i, tile := range state.Tiles {
		if !utf8.ValidString(tile.ID) || seen[tile.ID] {
			return nil, false
		}
		seen[tile.ID] = true
		if wanted[tile.ID] {
			indices = append(indices, i)
			delete(wanted, tile.ID)
		}
	}
	if len(wanted) > 0 {
		return nil, false
	}
	return indices, true
}

func (s *nativeSourceResolutionSession) physicalTileCallbackTrial() (*nativeSourceResolutionSession, func() error, error) {
	if !s.canUseActorSavepoint() {
		return s.ownedCallbackTrial()
	}
	indices, ok := physicalEventTileIndices(*s.state)
	if !ok {
		return s.ownedCallbackTrial()
	}
	return s.callbackTrialWithCopy(runtimeRulesForState, func(state State) (State, error) { return s.copyTileFields(state, indices, copyOwnedStateFields) })
}
