package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Proves the no-side-effect path of ExecutePersistantAgreements5532. This is
// NOT a foreign-compliance oracle: affected private research/pollution facts or
// a potentially positive violation require their real observer/event writers.
// A false result leaves the WHOLE callback pending, never a partial check.
func nativeSourcePersistentAgreementsHaveNoEffect(ctx context.Context, s State, ref NativeSourceCallbackReference, r *rules.RuntimeRules) (bool, error) {
	if ctx == nil || r == nil || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return false, ErrNativeSourceFrameUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	actor, exists := playerByIDValue(s, ref.Actor)
	if !exists || actor.NativeIndex == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	// LogViolationEvent834 rejects source0 before any mutation.
	if *actor.NativeIndex == 0 {
		return true, nil
	}
	cohort, err := nativeDiplomaticParticipantCohort(s)
	if err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(&s, ref.Actor)
	if row == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	for _, other := range cohort {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if *other.NativeIndex == 0 || other.ID == ref.Actor {
			continue
		}
		// Source only skips NULL objects, not existing inactive ones or no-contact
		// peers. Their real obligations can survive a loss of contact.
		if s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Commitments == nil || s.DiplomaticProtocol.Commitments.Version != rules.NativeDiplomaticTermsVersion || s.DiplomaticProtocol.Commitments.Rows == nil || s.ResearchStopsVersion != rules.OriginalResearchStopsVersion {
			return false, nil
		}
		relation := relationForPlayers(s, ref.Actor, other.ID)
		if relation != nil {
			for _, stop := range relation.ResearchStops {
				if stop.EndedTurn == nil && stop.ResearcherID == other.ID && stop.PartnerID == ref.Actor {
					// No read of the peer's canonical research target or science slider.
					// An active relevant stop needs authorized observation/compliance input.
					return false, nil
				}
			}
		}
		for _, promise := range s.DiplomaticProtocol.Commitments.Rows {
			if promise.EndedTurn != nil || promise.PromisorID != other.ID || promise.BeneficiaryID != ref.Actor {
				continue
			}
			kind := nativeCommitmentKind(promise.Term.Kind)
			if kind != "withdraw-troops" && kind != "reduce-pollution" && kind != "honor-pollution-agreement" {
				continue
			}
			if kind == "withdraw-troops" {
				peer := diplomacy.ParticipantPeerFor(&row.Core, other.ID)
				if peer != nil && peer.LastIncursion != nil && *peer.LastIncursion != int64(ref.PlayerRound) {
					continue
				}
			}
			// No live pollution pact means LogViolationEvent cannot penalize it. Do
			// not dereference the source's bad-agreement payload after its debug assert.
			if kind == "honor-pollution-agreement" && !NativeDiplomaticPactActive(s, ref.Actor, other.ID, "pollution-pact") {
				continue
			}
			clock := promise.SourceClock
			if clock == nil || clock.Version != NativeDiplomaticAgreementClockVersion || clock.End != nil || clock.Start.Round < 0 || clock.Start.Round > ref.PlayerRound {
				return false, nil
			}
			age := int64(ref.PlayerRound) - int64(clock.Start.Round)
			limit := int64(20)
			if kind == "reduce-pollution" {
				limit = 25
			}
			if kind == "honor-pollution-agreement" {
				limit = 10
			}
			if age <= limit {
				continue
			}
			// Potential current incursion or pollution violation: no fabricated none,
			// global private census, clamped cost or unjoined violation cancellation.
			return false, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return true, nil
}

// Integrity of retained data only, never permission to skip or execute a body.
func validateNativeSourceAgreementCheck(s State, row NativeDiplomaticParticipant, admitted ...*rules.RuntimeRules) error {
	return validateNativeSourceBeginCheck(s, row, row.LastAgreementCheck, NativeSourceCallbackDiplomatAgreements, admitted...)
}
func validateNativeSourceBeginCheck(s State, row NativeDiplomaticParticipant, ref *NativeSourceCallbackReference, kind NativeSourceCallbackKind, admitted ...*rules.RuntimeRules) error {
	if ref == nil {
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
	ordinal, known := nativeSourceCallbackOrdinal(ref.EventKind, ref.Callback)
	if ref.Version != rules.NativeSourceEventsVersion || ref.EventKind != NativeSourceEventBeginTurn || ref.Callback != kind || !known || ref.CallbackOrdinal != ordinal || ref.Actor != row.PlayerID || ref.EventActor != row.PlayerID || ref.NativeIdentityHash != row.NativeIdentityHash || ref.RulesHash != s.Rules.ContentHash || s.NativeDiplomacy == nil || ref.ProgramHash != s.NativeDiplomacy.CatalogHash {
		return fmt.Errorf("unbound source agreement check namespace")
	}
	if cursor == nil || cursor.SourceRound == nil || ref.FrameStage != NativeSourceStageCallback || ref.MatchCycle != 0 || ref.PlayerRound < 0 || ref.PlayerRound > *cursor.SourceRound || ref.ParticipantInvocation == 0 || ref.ParticipantInvocation > cursor.Invocation || ref.FrameTurn < row.BirthTurn || ref.FrameTurn > s.Phase.Turn || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil || ref.EventSerial == 0 || ref.EventSerial >= s.NativeSourceTurn.Events.NextSerial || ref.FrameGeneration == 0 || ref.FrameGeneration > s.NativeSourceTurn.Generation {
		return fmt.Errorf("unbound source agreement check frontier")
	}
	return nil
}

func (session *nativeSourceResolutionSession) checkPersistentAgreements() (bool, error) {
	if err := session.check(); err != nil {
		return false, err
	}
	s := session.state
	ref, err := CurrentNativeSourceCallbackReference(*s, session.actor, NativeSourceCallbackDiplomatAgreements)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(*s); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(s, session.actor)
	if row == nil || row.Incursion == nil {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	prior := row.Incursion.Callback
	if prior.Actor != ref.Actor || prior.EventActor != ref.EventActor || prior.EventSerial != ref.EventSerial || prior.PlayerRound != ref.PlayerRound || prior.ParticipantInvocation != ref.ParticipantInvocation || prior.FrameGeneration == math.MaxUint64 || prior.FrameGeneration+1 != ref.FrameGeneration {
		return false, ErrNativeSourceTurnCallbacksUnavailable
	}
	if row.LastAgreementCheck != nil && *row.LastAgreementCheck == ref {
		return false, fmt.Errorf("source persistent agreements already checked")
	}
	known, err := nativeSourcePersistentAgreementsHaveNoEffect(session.ctx, *s, ref, session.runtime)
	if err != nil || !known {
		return false, err
	}
	candidate := *s
	candidate.NativeDiplomacy = cloneNativeDiplomacyState(s.NativeDiplomacy)
	nativeDiplomaticParticipantFor(&candidate, session.actor).LastAgreementCheck = copyMapValue(&ref)
	if err := enterNativeSourceCallback(&candidate, NativeSourceCallbackDiplomatWorldUnion); err != nil {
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
