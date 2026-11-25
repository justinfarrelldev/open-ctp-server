package engine

// This is the narrow actual writer delta to a retained BEFORE-build census,
// not permission to replace an absent past roster with today's inventory. It
// never changes Strengths/Map. Only an actual bound later same-round completed
// production record may explain this specific new member.
func nativeSourceUnitProducedAfter(state State, u *Unit, prior NativeSourceCallbackReference) bool {
	if u == nil || u.OwnerID != prior.Actor || prior.FrameTurn != state.Phase.Turn || state.NativeSourceTurn == nil || state.NativeSourceTurn.Events == nil {
		return false
	}
	for _, c := range state.Cities {
		if c.OwnerID != u.OwnerID || c.NativeEconomy == nil || c.NativeEconomy.TurnState == nil {
			continue
		}
		b := c.NativeEconomy.TurnState.UnitBuild
		if b == nil || !b.Completed || b.UnitID != u.ID || b.ArmyID != u.ArmyID || b.UnitTypeID != u.TypeID || b.CreatedArmySerial == 0 || b.ZeroSerials[0] == 0 || b.ZeroSerials[1] == 0 {
			continue
		}
		ref := b.Producer
		if ref.Version == prior.Version && ref.RulesHash == prior.RulesHash && ref.ProgramHash == prior.ProgramHash && ref.NativeIdentityHash == prior.NativeIdentityHash && ref.Actor == prior.Actor && ref.EventActor == prior.Actor && ref.FrameTurn == prior.FrameTurn && ref.PlayerRound == prior.PlayerRound && ref.ParticipantInvocation == prior.ParticipantInvocation && ref.FrameGeneration > prior.FrameGeneration && ref.EventSerial > prior.EventSerial && ref.EventKind == NativeSourceEventBuildFront && ref.Callback == NativeSourceCallbackBuildFront && ref.CallbackOrdinal == 0 && ref.MatchCycle == 0 && b.CreateSerial > ref.EventSerial && b.CreatedArmySerial > b.CreateSerial && b.CreatedArmySerial < state.NativeSourceTurn.Events.NextSerial {
			return true
		}
	}
	return false
}
