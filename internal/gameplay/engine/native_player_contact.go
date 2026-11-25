package engine

// An unjoined DoVision could discover foreign units/cities. Invalidation may
// inspect authoritative mechanics; it exports no foreign census and never
// creates contact knowledge. No foreign object means no ContactMade call.
func invalidateNativeContactsForUnjoinedVision(state *State, actor string) {
	if state == nil {
		return
	}
	// Player::ContactMade only updates an unset directional bit. Discovery
	// between already acquainted owners cannot change either contact history.
	foreign := make(map[string]bool)
	for _, u := range state.Units {
		if u.OwnerID != actor {
			foreign[u.OwnerID] = true
		}
	}
	for _, c := range state.Cities {
		if c.OwnerID != actor {
			foreign[c.OwnerID] = true
		}
	}
	uncertain := make(map[string]bool)
	for peer := range foreign {
		a, b := nativeDirectionalContactEstablished(*state, actor, peer), nativeDirectionalContactEstablished(*state, peer, actor)
		if !a {
			uncertain[actor] = true
		}
		if !b {
			uncertain[peer] = true
		}
		// The last directional discovery can trigger either party's greeting.
		if !a || !b {
			for _, id := range []string{actor, peer} {
				if row := nativeDiplomaticParticipantFor(state, id); row != nil {
					row.Greetings = nil
				}
			}
		}
	}
	for owner := range uncertain {
		invalidateNativePlayerContactHistory(state, owner)
	}
}

func nativeDirectionalContactEstablished(s State, observer, peer string) bool {
	p, ok := playerByIDValue(s, peer)
	n := nationForID(&s, nationForPlayer(s, observer))
	return ok && p.NativeIndex != nil && *p.NativeIndex >= 0 && *p.NativeIndex < 32 && n != nil && n.NativeParticipant != nil && n.NativeParticipant.ContactedPlayers != nil && *n.NativeParticipant.ContactedPlayers&(1<<uint(*p.NativeIndex)) != 0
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
