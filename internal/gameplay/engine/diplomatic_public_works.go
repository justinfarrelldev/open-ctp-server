package engine

// CanonicalAllowsAlliedPublicWorks reports ONLY the ordinary actual alliance
// fact. It grants no terrain, improvement, player-index, cost or phase permission.
// Missing/corrupt native authority is unknown, never a legacy treaty fallback.
func CanonicalAllowsAlliedPublicWorks(state State, actor, owner string) (allowed bool, known bool) {
	from, fromKnown := playerByIDValue(state, actor)
	to, toKnown := playerByIDValue(state, owner)
	if !fromKnown || !toKnown || from.Lifecycle != PlayerActive || to.Lifecycle != PlayerActive || state.Terminal.Ended {
		return false, false
	}
	if actor == owner {
		return true, true
	}
	if state.DiplomaticProtocol == nil || validateDiplomaticProtocol(state) != nil {
		return false, false
	}
	return !playersAtWar(state, actor, owner) && NativeDiplomaticPactActive(state, actor, owner, "alliance"), true
}
