package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

func nativeFieldWarCanRecordBattle(last *NativeSourceWarInterval, atWar bool, round int32) bool {
	return atWar && last != nil && last.End == nil && last.Start.Round >= 0 && last.Start.Round < round
}

// LogViolationEvent(CEASEFIRE) recursively checks these agreements even when
// the two sides are already at war. Do not silently omit their regard, trust,
// messages or cancellation. Same-round preemptive costs remain a separate case.
func nativeFieldBattleHasObligations(s State, attacker, defender string) bool {
	if s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Pacts == nil || s.DiplomaticProtocol.Commitments == nil || s.DiplomaticProtocol.Commitments.Rows == nil {
		return true
	}
	for _, kind := range []string{"ceasefire", "peace", "alliance", "military-pact", "trade", "research-pact", "pollution-pact"} {
		if NativeDiplomaticPactActive(s, attacker, defender, kind) {
			return true
		}
	}
	for _, row := range s.DiplomaticProtocol.Commitments.Rows {
		if row.EndedTurn == nil && row.PromisorID == attacker && row.BeneficiaryID == defender && nativeCommitmentKind(row.Term.Kind) == "withdraw-troops" {
			return true
		}
	}
	return false
}

func nativeFieldBattleNormalWar(s State, attacker, defender string, r *rules.RuntimeRules) error {
	if s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || s.NativeSourceTurn.Events.SelectedActor != attacker || s.NativeDiplomacy == nil || s.NativeDiplomacy.Wars == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	if err := validateNativeDiplomaticWars(s, r); err != nil {
		return err
	}
	if err := validateDiplomaticProtocol(s); err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(s, attacker, r)
	if err != nil || cursor == nil || cursor.SourceRound == nil {
		return ErrNativeSourceFrameUnavailable
	}
	i := nativeWarPairIndex(s.NativeDiplomacy.Wars, attacker, defender)
	if i < 0 || !nativeFieldWarCanRecordBattle(s.NativeDiplomacy.Wars.Pairs[i].Last, playersAtWar(s, attacker, defender), *cursor.SourceRound) || nativeFieldBattleHasObligations(s, attacker, defender) {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	return nil
}

func recordNativeFieldBattleHotwar(s *State, ref NativeSourceCallbackReference, attacker, defender Player, r *rules.RuntimeRules) error {
	if attacker.NativeIndex == nil || defender.NativeIndex == nil || *attacker.NativeIndex < 0 || *attacker.NativeIndex >= rules.OriginalMaxPlayers {
		return ErrNativeSourceFrameUnavailable
	}
	if *attacker.NativeIndex == 0 || *defender.NativeIndex == 0 {
		return nil // Source LogViolationEvent exits for either neutral party.
	}
	if err := nativeFieldBattleNormalWar(*s, attacker.ID, defender.ID, r); err != nil {
		return err
	}
	if ref.Actor != attacker.ID || ref.Callback != NativeSourceCallbackBattleAftermathRegard || ref.PlayerRound < 1 {
		return ErrNativeSourceFrameUnavailable
	}
	victim := nativeDiplomaticParticipantFor(s, defender.ID)
	if victim == nil || victim.Hotwar == nil || validateNativeDiplomaticHotwarValues(victim.Hotwar) != nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	next := cloneNativeDiplomaticHotwarHistory(victim.Hotwar)
	round := ref.PlayerRound
	next.Attacks[*attacker.NativeIndex] = &round
	victim.Hotwar = next
	return nil
}
