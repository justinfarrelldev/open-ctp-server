package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const nativeDiplomaticIncursionVersion = "ctp2-source-incursion-mask-v1"

// A completed source computation, not command/movement authority. Missing means
// unknown; a numeric mask/receipt cannot execute a callback or hydrate history.
type NativeDiplomaticIncursion struct {
	Version  string                        `json:"version"`
	Mask     uint32                        `json:"mask"`
	Slots    int                           `json:"slots"`
	Callback NativeSourceCallbackReference `json:"callback"`
}

func (p *NativeDiplomaticIncursion) UnmarshalJSON(raw []byte) error {
	type plain NativeDiplomaticIncursion
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeDiplomaticIncursion(next)
	return nil
}
func validateNativeDiplomaticIncursion(s State, row NativeDiplomaticParticipant, admitted ...*rules.RuntimeRules) error {
	p := row.Incursion
	if p == nil {
		return nil
	}
	r, err := nativeValidationRuntime(s, admitted)
	if err != nil {
		return err
	}
	cursor, err := nativeParticipantCursorFor(s, row.PlayerID, r)
	if err != nil {
		return err
	}
	return validateIncursionWithCursor(s, row, cursor)
}

func validateIncursionWithCursor(s State, row NativeDiplomaticParticipant, cursor *NativeParticipantCursor) error {
	p := row.Incursion
	ref := p.Callback
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if p.Version != nativeDiplomaticIncursionVersion || p.Mask&1 == 0 || p.Slots < 1 || p.Slots > rules.OriginalMaxPlayers || (p.Slots < 32 && p.Mask>>uint(p.Slots) != 0) || cursor == nil || cursor.SourceRound == nil {
		return fmt.Errorf("invalid source incursion cache")
	}
	actor, exists := playerByIDValue(s, row.PlayerID)
	if !exists || actor.NativeIndex == nil || *actor.NativeIndex >= p.Slots || p.Mask&(uint32(1)<<uint(*actor.NativeIndex)) == 0 {
		return fmt.Errorf("source incursion lost self permission")
	}
	if ref.Version != rules.NativeSourceEventsVersion || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.EventKind != NativeSourceEventBeginTurn || ref.Callback != NativeSourceCallbackDiplomatIncursion || !known || ref.CallbackOrdinal != ordinal || ref.RulesHash != s.Rules.ContentHash || ref.NativeIdentityHash != row.NativeIdentityHash || s.NativeDiplomacy == nil || ref.ProgramHash != s.NativeDiplomacy.CatalogHash {
		return fmt.Errorf("unbound source incursion namespace")
	}
	if ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > s.Phase.Turn || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation || ref.EventSerial == 0 || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial {
		return fmt.Errorf("unbound source incursion frontier")
	}
	return nil
}

// Source Diplomat::ComputeEffectiveRegard(COLDWAR_REGARD), not a simple numeric
// <=300 comparison: declared war wins; undesired cold war is suppressed by peace.
func nativeSourceEffectiveColdwar(s State, row *NativeDiplomaticParticipant, peer string) (bool, bool) {
	own, _ := playerByIDValue(s, row.PlayerID)
	// AgreementMatrix::HasAgreement284 rejects sender0 independently of
	// whatever ordinary hostility or cached data surrounds the neutral actor.
	agreements := own.NativeIndex != nil && *own.NativeIndex > 0
	if agreements && playersAtWar(s, row.PlayerID, peer) {
		return true, true
	}
	p := diplomacy.ParticipantPeerFor(&row.Core, peer)
	if p == nil || !p.RegardComplete {
		return false, false
	}
	if p.Regard.Effective > diplomacy.DiplomaticColdwarRegard {
		return false, true
	}
	if !agreements || !NativeDiplomaticPactActive(s, row.PlayerID, peer, "peace") {
		return true, true
	}
	if !p.WarDesire.Known {
		return false, false
	}
	return p.WarDesire.Value, true
}
func nativeSourceOwnWithdrawal(s State, actor, peer string) (bool, bool) {
	own, known := playerByIDValue(s, actor)
	if known && own.NativeIndex != nil && *own.NativeIndex == 0 {
		return false, true
	}
	if s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Commitments == nil || s.DiplomaticProtocol.Commitments.Version != rules.NativeDiplomaticTermsVersion {
		return false, false
	}
	for _, promise := range s.DiplomaticProtocol.Commitments.Rows {
		// Reciprocal proposal names map to the actual promisor, not the sender or
		// beneficiary. A peer's promise to us does not restrict our movement.
		if promise.EndedTurn == nil && promise.PromisorID == actor && promise.BeneficiaryID == peer && nativeCommitmentKind(promise.Term.Kind) == "withdraw-troops" {
			return true, true
		}
	}
	return false, true
}
func computeNativeSourceIncursionMask(ctx context.Context, s State, actor string, r *rules.RuntimeRules) (uint32, bool, error) {
	if ctx == nil {
		return 0, false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	own, exists := playerByIDValue(s, actor)
	row := nativeDiplomaticParticipantFor(&s, actor)
	if !exists || own.NativeIndex == nil || *own.NativeIndex < 0 || *own.NativeIndex >= rules.OriginalMaxPlayers || row == nil || s.DiplomaticProtocol == nil {
		return 0, false, ErrNativeDiplomaticParticipantUnavailable
	}
	cohort, err := nativeDiplomaticParticipantCohort(s)
	if err != nil {
		return 0, false, err
	}
	slots := make(map[int]string, len(cohort))
	count := 0
	for _, p := range cohort {
		slots[*p.NativeIndex] = p.ID
		if *p.NativeIndex+1 > count {
			count = *p.NativeIndex + 1
		}
	}
	// CtpAi::Resize1835 derives s_maxPlayers from existing g_player objects,
	// NOT the capacity32. Null holes inside that range still receive bits.
	mask := uint32(1)
	for slot := 1; slot < count; slot++ {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		bit := uint32(1) << uint(slot) // unsigned: valid also at source slot31
		peer, exists := slots[slot]
		if slot == *own.NativeIndex || !exists {
			mask |= bit
			continue
		}
		contact, err := nativeSourceHasContactWith(ctx, s, actor, peer, r)
		if errors.Is(err, errNativeWonderEffectUnavailable) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, err
		}
		if !contact {
			mask |= bit
			continue
		}
		if *own.NativeIndex > 0 && (NativeDiplomaticPactActive(s, actor, peer, "military-pact") || NativeDiplomaticPactActive(s, actor, peer, "alliance")) {
			mask |= bit
			continue
		}
		withdraw, withdrawKnown := nativeSourceOwnWithdrawal(s, actor, peer)
		if withdrawKnown && withdraw {
			continue
		}
		cold, coldKnown := nativeSourceEffectiveColdwar(s, row, peer)
		if coldKnown && !cold {
			continue
		}
		if !coldKnown || !withdrawKnown {
			return 0, false, nil
		}
		mask |= bit
	}
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	return mask, true, nil
}

func (session *nativeSourceResolutionSession) computeIncursionPermissions() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	s := session.state
	ref, err := CurrentNativeSourceCallbackReference(*s, session.actor, NativeSourceCallbackDiplomatIncursion)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(s, session.actor)
	if row == nil || row.PolicyCandidates == nil || row.PolicyCandidates.LastDiplomaticSchedule == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.PolicyCandidates.LastDiplomaticSchedule
	if prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration == math.MaxUint64 || prior.FrameGeneration+1 != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if row.Incursion != nil && reflect.DeepEqual(row.Incursion.Callback, ref) {
		return false, fmt.Errorf("source incursion already applied")
	}
	mask, known, err := computeNativeSourceIncursionMask(session.ctx, *s, session.actor, session.runtime)
	if err != nil || !known {
		return false, err
	}
	candidate := *s
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(s.NativeDiplomacy)
	cohort, err := nativeDiplomaticParticipantCohort(candidate)
	if err != nil {
		return false, err
	}
	count := 0
	for _, p := range cohort {
		if *p.NativeIndex+1 > count {
			count = *p.NativeIndex + 1
		}
	}
	nativeDiplomaticParticipantFor(&candidate, session.actor).Incursion = &NativeDiplomaticIncursion{Version: nativeDiplomaticIncursionVersion, Mask: mask, Slots: count, Callback: ref}
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackDiplomatAgreements); err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(candidate); err != nil {
		return false, err
	}
	if err := session.ctx.Err(); err != nil {
		return false, err
	}
	s.NativeDiplomacy, s.NativeSourceTurn = candidate.NativeDiplomacy, candidate.NativeSourceTurn
	return true, nil
}
