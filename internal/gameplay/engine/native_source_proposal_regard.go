package engine

import (
	"context"
	"strconv"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/diplomacy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// ProposalAnalysis uses the counterpart's policy for both directions (AI-061).
// A value is available without private input only if every pinned effective
// Diplomacy record gives the same coefficient. No current policy is read.
func invariantEndEmbargoRegard(r *rules.RuntimeRules) ([2]int64, bool, error) {
	var result [2]int64
	if r == nil || r.NativeController == nil {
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
		hasElement := false
		for _, element := range policy.Elements("ProposalElement") {
			if element.FirstValue("Proposal") != nativeEndEmbargoRecord {
				continue
			}
			if hasElement {
				return result, false, nil
			}
			hasElement = true
			// The first result belongs to the proposer, the second to the
			// responding player; the source accessor names are reversed.
			for i, field := range []string{"ReceiverRegardResult", "SenderRegardResult"} {
				value := element.FirstValue(field)
				if value == "" {
					return result, false, nil
				}
				current[i], err = strconv.ParseInt(value, 10, 32)
				if err != nil {
					return result, false, err
				}
			}
		}
		if !hasElement || found && current != result {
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

// First reciprocal negotiation only: no previous agreement of this type and
// this non-fiscal term has no profit adjustment. Execute_Agreement computes
// before AgreementMatrix::SetAgreement. LogRegardEvent stamps current round+1.
func logSourceEndEmbargoRegard(ctx context.Context, state *State, sender, receiver string, round int32, r *rules.RuntimeRules) error {
	values, known, err := invariantEndEmbargoRegard(r)
	if err != nil {
		return err
	}
	if !known || round < 1 {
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
