package engine

// An unjoined DoVision could discover foreign units/cities. Invalidation may
// inspect authoritative mechanics; it exports no foreign census and never
// creates contact knowledge. No foreign object means no ContactMade call.
func invalidateNativeContactsForUnjoinedVision(state *State, actor string) {
	if state == nil {
		return
	}
	foreign := false
	for _, u := range state.Units {
		if u.OwnerID != actor {
			foreign = true
			break
		}
	}
	if !foreign {
		for _, c := range state.Cities {
			if c.OwnerID != actor {
				foreign = true
				break
			}
		}
	}
	if !foreign {
		return
	}
	for _, p := range state.Players {
		invalidateNativePlayerContactHistory(state, p.ID)
	}
}

// An ordinary relation boolean is not evidence of Player::ContactMade's
// directional discovery bits. Missing history is never repaired from a census.
func invalidateNativePlayerContactHistory(state *State, actor string) {
	if state == nil {
		return
	}
	if row := nativeDiplomaticParticipantFor(state, actor); row != nil {
		row.Greetings = nil
	}
	n := nationForID(state, nationForPlayer(*state, actor))
	if n == nil || n.NativeParticipant == nil || n.NativeParticipant.ContactedPlayers == nil {
		return
	}
	n.NativeParticipant = cloneNativeParticipantCursor(n.NativeParticipant)
	n.NativeParticipant.ContactedPlayers = nil
}
