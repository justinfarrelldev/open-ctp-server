package engine

import (
	"context"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// OwnNativeSourceWarDeclaration describes an ordinary, legal declaration at
// SetDiplomaticState. Missing intelligence never stands for a desire for war.
func OwnNativeSourceWarDeclaration(ctx context.Context, s State, ref NativeSourceCallbackReference) (bool, error) {
	if err := ValidateNativeSourceCallbackReference(s, ref, NativeSourceCallbackDiplomaticSelect, ref.Actor); err != nil {
		return false, err
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return false, err
	}
	if r.NativeFairMotivationsVersion != rules.NativeFairMotivationsVersion || playersAtWar(s, ref.Actor, ref.SubjectID) {
		return false, nil
	}
	row := nativeDiplomaticParticipantFor(&s, ref.Actor)
	if row == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	peer := diplomacy.ParticipantPeerFor(&row.Core, ref.SubjectID)
	if peer == nil || !peer.RegardComplete || nativeSourcePeacefulPublicRegard(s, ref.Actor, ref.SubjectID, peer.Regard.Total) > diplomacy.DiplomaticHotwarRegard || !peer.WarDesire.Known || !peer.WarDesire.Value {
		return false, nil
	}
	n := nationForID(&s, row.NationID)
	if n == nil || n.NativeIdentity == nil {
		return false, ErrNativeSourceFrameUnavailable
	}
	program, err := r.NativeController.Program()
	if err != nil {
		return false, err
	}
	personality, ok := program.Record("Personality", n.NativeIdentity.PersonalityID)
	if !ok {
		return false, ErrNativeSourceFrameUnavailable
	}
	if personality.Record.FirstValue("Trustworthiness") == "Chaotic" {
		return false, nil
	}
	peace, _, known, err := SourceDiplomaticWarDurations(s, ref.Actor, ref.SubjectID)
	if err != nil || !known || peace >= 0 && peace <= 5 {
		return false, err
	}
	count, err := nativeSourceOwnAtWarCount(ctx, s, ref.Actor, r)
	if err != nil || count != 0 {
		return false, err
	}
	// Any eligible, as-yet-unconsumed source threats run first. The callback
	// resumes after their real body and rechecks natural declaration.
	policy := nativeParticipantPolicy(&s, ref.Actor)
	if policy != nil && policy.PolicyPhase != nil {
		phase := policy.PolicyPhase
		for _, target := range phase.ConsumedTargets {
			if target == ref.SubjectID {
				return true, nil
			}
		}
		for _, t := range phase.Eligible {
			if t.ToPlayerID == ref.SubjectID {
				return false, nil
			}
		}
	}
	return true, nil
}
