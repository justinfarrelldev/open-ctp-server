package engine

import (
	"context"
	"fmt"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// nativeComputeTradePiracyRisk is the endpoint overload4799: FIRST matching
// unsuppressed history, inclusive event threshold, no current route/map scan.
// Unknown promise completions are merged, never guessed false. Threshold is
// lazy/defined (AI113); empty/nonmatching histories need no optional getter.
func nativeComputeTradePiracyRisk(ctx context.Context, events []NativeDiplomaticPiracyEvent, source, dest string, stop func(string) (bool, bool, error), threshold func() (int32, bool, error)) (bool, bool, error) {
	if ctx == nil || stop == nil || threshold == nil {
		return false, false, fmt.Errorf("piracy risk requires bounded inputs")
	}
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	if events == nil {
		return false, false, nil
	}
	var outcomes uint8 // Earlier unknown promise paths:1=false,2=true.
	loaded, limitKnown := false, false
	var limit int32
	read := func() (int32, bool, error) {
		if !loaded {
			value, known, err := threshold()
			if err != nil {
				return 0, false, err
			}
			limit, limitKnown, loaded = value, known, true
		}
		return limit, limitKnown, nil
	}
	decide := func(mask uint8) (bool, bool, error) {
		if err := ctx.Err(); err != nil {
			return false, false, err
		}
		switch mask {
		case 1:
			return false, true, nil
		case 2:
			return true, true, nil
		default:
			return false, false, nil
		}
	}
	for _, event := range events {
		if err := ctx.Err(); err != nil {
			return false, false, err
		}
		if event.SourceCityID != source || event.DestinationCityID != dest {
			continue
		}
		if event.AccumulatedEvents < 1 {
			return false, false, fmt.Errorf("invalid source piracy counter")
		}
		suppressed, known, err := stop(event.PiratingPlayerID)
		if err != nil {
			return false, false, err
		}
		if known && suppressed {
			continue
		}
		value, defined, err := read()
		if err != nil {
			return false, false, err
		}
		possible := uint8(3)
		if defined {
			possible = 1
			if event.AccumulatedEvents >= value {
				possible = 2
			}
		}
		outcomes |= possible
		if known {
			return decide(outcomes)
		} // This path cannot skip the current entry.
	}
	return decide(outcomes | 1) // Remaining promise completions reach source FALSE.
}

// OwnNativeTradeRoutePiracyRisk exposes ONLY the owner's retained history
// predicate. It grants no visibility, destination identity, route/path or body
// authority; the candidate/current-export producer must bind those separately.
func OwnNativeTradeRoutePiracyRisk(ctx context.Context, s State, actor, sourceID, destID string) (bool, error) {
	if ctx == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return false, err
	}
	if err := validateNativeDiplomaticParticipants(s, r); err != nil {
		return false, err
	}
	row := nativeDiplomaticParticipantFor(&s, actor)
	if row == nil || row.Piracy == nil {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	if !physicalBodyToken(sourceID) || !physicalBodyToken(destID) {
		return false, ErrNativeEconomyUnavailable
	}
	threshold := func() (int32, bool, error) {
		if r == nil || r.NativeController == nil {
			return 0, false, nil
		}
		cursor, err := nativeParticipantCursorFor(s, actor, r)
		if err != nil {
			return 0, false, err
		}
		if cursor == nil {
			return 0, false, nil
		}
		p, err := r.NativeController.Program()
		if err != nil {
			return 0, false, err
		}
		_, strategy, err := p.AdvanceRetainedStrategy(cursor.CurrentStrategy, nil)
		if err != nil {
			return 0, false, err
		}
		raw, defined := strategy.Scalar("MaxPiracyEvents")
		if !defined {
			return 0, false, nil
		}
		value, err := strconv.ParseInt(raw, 10, 32)
		return int32(value), true, err
	}
	promiseLoaded := false
	stop := func(pirate string) (bool, bool, error) {
		// AgreementMatrix::HasAgreement rejects either source0 endpoint before
		// looking up an agreement; do not demand irrelevant missing ledgers.
		owner, ownerKnown := playerByIDValue(s, actor)
		other, otherKnown := playerByIDValue(s, pirate)
		if !ownerKnown || !otherKnown {
			return false, false, ErrNativeDiplomaticParticipantUnavailable
		}
		if owner.NativeIndex != nil && *owner.NativeIndex == 0 || other.NativeIndex != nil && *other.NativeIndex == 0 {
			return false, true, nil
		}
		if r == nil || r.NativeDiplomaticTermsVersion != rules.NativeDiplomaticTermsVersion || s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Commitments == nil || s.DiplomaticProtocol.Commitments.Rows == nil {
			return false, false, nil
		}
		if !promiseLoaded {
			if err := validateNativeCommitments(s, r); err != nil {
				return false, false, err
			}
			promiseLoaded = true
		}
		for _, promise := range s.DiplomaticProtocol.Commitments.Rows {
			if promise.EndedTurn == nil && promise.PromisorID == pirate && promise.BeneficiaryID == actor && nativeCommitmentKind(promise.Term.Kind) == "stop-piracy" {
				return true, true, nil
			}
		}
		return false, true, nil
	}
	risk, known, err := nativeComputeTradePiracyRisk(ctx, row.Piracy.Events, sourceID, destID, stop, threshold)
	if err != nil {
		return false, err
	}
	if !known {
		return false, ErrNativeDiplomaticParticipantUnavailable
	}
	return risk, nil
}
