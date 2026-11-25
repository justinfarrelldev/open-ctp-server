package engine

import (
	"context"
	"math"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func nativeSourceOfferTermRecord(kind string) string {
	switch kind {
	case "request-end-embargo":
		return nativeEndEmbargoRecord
	case "peace":
		return "PROPOSAL_TREATY_PEACE"
	case "request-map":
		return "PROPOSAL_REQUEST_MAP"
	case "offer-map":
		return "PROPOSAL_OFFER_MAP"
	}
	return ""
}

// ProposalAnalysis reads each counterpart's coefficient (AI-061). Only a
// value common to all pinned policy records can be used without their private
// policy selection. Check the actual source type-to-element slots.
func invariantSourceOfferRegard(r *rules.RuntimeRules, terms nativeSourceOfferTerms) ([2]int64, bool, error) {
	return invariantSourceOfferRegardAtAge(r, terms, -1)
}

func invariantSourceOfferRegardAtAge(r *rules.RuntimeRules, terms nativeSourceOfferTerms, age int64) ([2]int64, bool, error) {
	var result [2]int64
	if r == nil || r.NativeController == nil || !terms.valid() {
		return result, false, ErrNativeSourceFrameUnavailable
	}
	p, err := r.NativeController.Program()
	if err != nil {
		return result, false, err
	}
	found := false
	for _, record := range p.Records("Diplomacy") {
		policy, err := p.Diplomacy(record.Record.ID)
		if err != nil {
			return result, false, err
		}
		var current [2]int64
		for _, kind := range [...]string{terms.Kind, terms.SecondKind} {
			if kind == "" {
				continue
			}
			element, ok := nativeSourceProposalElement(p, policy, nativeSourceOfferTermRecord(kind))
			if !ok {
				return result, false, nil
			}
			// The first result belongs to the proposer, the second to the
			// responding player; the source accessor names are reversed.
			var contribution [2]int64
			for i, field := range [...]string{"ReceiverRegardResult", "SenderRegardResult"} {
				value := element.FirstValue(field)
				if value == "" {
					return result, false, nil
				}
				delta, err := strconv.ParseInt(value, 10, 32)
				if err != nil {
					return result, false, err
				}
				contribution[i] = delta
			}
			if terms != nativePeaceTerms {
				contribution, err = scaleNativeAgreementRegard(contribution, age)
				if err != nil {
					return result, false, err
				}
			}
			for i, delta := range contribution {
				current[i] += delta
				if current[i] < math.MinInt32 || current[i] > math.MaxInt32 {
					return result, false, nil
				}
			}
		}
		if found && current != result {
			return result, false, nil
		}
		result, found = current, true
	}
	return result, found, nil
}

func sourceOfferRegardExplanation(sender bool, delta int64) string {
	if sender && delta > 0 {
		return "REGARD_EVENT_POSITIVE_SENDER_DIPLOMACY_RESULT"
	}
	if sender {
		return "REGARD_EVENT_NEGATIVE_SENDER_DIPLOMACY_RESULT"
	}
	if delta > 0 {
		return "REGARD_EVENT_POSITIVE_RECEIVER_DIPLOMACY_RESULT"
	}
	return "REGARD_EVENT_NEGATIVE_RECEIVER_DIPLOMACY_RESULT"
}

// ProposalAnalysis::ComputeResult 276–285, 500–509, 535–539. Never agreed gives
// full regard, years 0–19 scale proportionally, and at 20+ neither branch
// assigns a nonzero scale. Truncate each signed contribution toward zero.
func scaleNativeAgreementRegard(values [2]int64, age int64) ([2]int64, error) {
	switch {
	case age < -1:
		return [2]int64{}, ErrNativeSourceTurnCallbacksUnavailable
	case age == -1:
		return values, nil
	case age >= 20:
		return [2]int64{}, nil
	default:
		scale := float64(age) / 20
		return [2]int64{int64(scale * float64(values[0])), int64(scale * float64(values[1]))}, nil
	}
}

// Execute_Agreement applies regard before registering the new agreement.
func logSourceOfferRegard(ctx context.Context, state *State, sender, receiver string, round int32, terms nativeSourceOfferTerms, r *rules.RuntimeRules) error {
	if round < 1 {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	row := nativeDiplomaticParticipantFor(state, sender)
	if row == nil {
		return ErrNativeDiplomaticParticipantUnavailable
	}
	age := nativeSourceAcceptedRecipeAge(row.SourceOfferHistory, receiver, terms, int64(round))
	if age == nil {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	values, known, err := invariantSourceOfferRegardAtAge(r, terms, *age)
	if err != nil {
		return err
	}
	if !known {
		return ErrNativeSourceTurnCallbacksUnavailable
	}
	for i, pair := range [][2]string{{sender, receiver}, {receiver, sender}} {
		row := nativeDiplomaticParticipantFor(state, pair[0])
		if row == nil {
			return ErrNativeDiplomaticParticipantUnavailable
		}
		if delta := values[i]; delta != 0 {
			row.Core, err = diplomacy.LogParticipantRegard(ctx, row.Core, pair[1], diplomacy.RegardDiplomacy, int64(round), delta, -1, sourceOfferRegardExplanation(i == 0, delta))
			if err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}
