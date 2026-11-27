package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

const NativeDiplomaticAgreementClockVersion = "ctp2-source-agreement-clock-v1"

// Ordinary accepted agreement chronology. The compatibility StartedTurn fields
// remain logical years; this optional child is never reconstructed from them.
// NativeSourceWarDate is the shared selected-source frontier stamp (no war data).
type NativeSourceAgreementClock struct {
	Version string               `json:"version"`
	Start   NativeSourceWarDate  `json:"start"`
	End     *NativeSourceWarDate `json:"end,omitempty"`
}

func (p *NativeSourceAgreementClock) UnmarshalJSON(raw []byte) error {
	type plain NativeSourceAgreementClock
	var next plain
	if err := decodeNativeGenesisObject(raw, &next); err != nil {
		return err
	}
	*p = NativeSourceAgreementClock(next)
	return nil
}
func cloneNativeSourceAgreementClock(p *NativeSourceAgreementClock) *NativeSourceAgreementClock {
	if p == nil {
		return nil
	}
	next := *p
	next.End = copyMapValue(next.End)
	return &next
}
func newNativeSourceAgreementClock(s State) (*NativeSourceAgreementClock, error) {
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	if !nativeDiplomaticParticipantSelected(r) || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion {
		return nil, nil
	}
	date, err := currentNativeSourceWarDate(s, r)
	if err != nil {
		return nil, err
	}
	if err := validateNativeSourceDiplomaticDate(s, r, date); err != nil {
		return nil, err
	}
	return &NativeSourceAgreementClock{Version: NativeDiplomaticAgreementClockVersion, Start: date}, nil
}
func closeNativeSourceAgreementClock(s State, p *NativeSourceAgreementClock) (*NativeSourceAgreementClock, error) {
	if p == nil {
		return nil, nil
	} // Older UNKNOWN start cannot acquire invented end proof.
	if p.End != nil {
		return cloneNativeSourceAgreementClock(p), nil
	}
	r, err := runtimeRulesForState(s)
	if err != nil {
		return nil, err
	}
	date, err := currentNativeSourceWarDate(s, r)
	if err != nil {
		return nil, err
	}
	next := cloneNativeSourceAgreementClock(p)
	next.End = &date
	if err := validateNativeSourceAgreementClock(s, r, next, true); err != nil {
		return nil, err
	}
	return next, nil
}
func validateNativeSourceDiplomaticDate(s State, r *rules.RuntimeRules, d NativeSourceWarDate) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeSourceDiplomaticDate(d)
}

func (read *participantValidationRead) validateNativeSourceDiplomaticDate(d NativeSourceWarDate) error {
	s, r := *read.state, read.runtime
	p := s.NativeDiplomacy
	if !nativeDiplomaticParticipantSelected(r) || r.NativeSourceEventsVersion != rules.NativeSourceEventsVersion || p == nil || p.Version != rules.NativeDiplomaticParticipantVersion || p.RulesHash != s.Rules.ContentHash || s.DiplomaticProtocol == nil || p.GameID != s.DiplomaticProtocol.GameID || p.CatalogHash != s.DiplomaticProtocol.CatalogHash || s.NativeSourceTurn == nil || s.NativeSourceTurn.Events == nil {
		return ErrNativeSourceFrameUnavailable
	}
	if d.Round < 1 || d.EventSerial == 0 || d.EventSerial >= s.NativeSourceTurn.Events.NextSerial || d.FrameGeneration == 0 || d.FrameGeneration > s.NativeSourceTurn.Generation || d.Revision < 0 || d.Revision > s.Revision || d.Sequence < 0 || d.Sequence > s.EventSequence {
		return fmt.Errorf("source diplomatic date outside actual frontier")
	}
	cursor, err := read.cursor(d.SelectedActor)
	if err != nil || cursor == nil || cursor.SourceRound == nil || d.Round > *cursor.SourceRound {
		return ErrNativeSourceFrameUnavailable
	}
	return nil
}
func validateNativeSourceAgreementClock(s State, r *rules.RuntimeRules, p *NativeSourceAgreementClock, ended bool) error {
	read := participantValidationRead{state: &s, runtime: r}
	return read.validateNativeSourceAgreementClock(p, ended)
}

func (read *participantValidationRead) validateNativeSourceAgreementClock(p *NativeSourceAgreementClock, ended bool) error {
	if p == nil {
		return nil
	}
	if p.Version != NativeDiplomaticAgreementClockVersion || ended != (p.End != nil) {
		return fmt.Errorf("source agreement clock disagrees with actual ended state")
	}
	if err := read.validateNativeSourceDiplomaticDate(p.Start); err != nil {
		return err
	}
	if p.End != nil {
		if err := read.validateNativeSourceDiplomaticDate(*p.End); err != nil {
			return err
		}
		if p.End.Round < p.Start.Round || p.End.Revision < p.Start.Revision || p.End.Sequence < p.Start.Sequence || p.End.FrameGeneration < p.Start.FrameGeneration {
			return fmt.Errorf("source agreement ends before actual start")
		}
	}
	return nil
}
func nativeSourceFollowThroughDue(kind string, start, round int32) (bool, error) {
	if start < 0 || round < start {
		return false, fmt.Errorf("invalid source agreement duration")
	}
	duration := round - start
	switch kind {
	case "withdraw-troops":
		return duration > 20, nil
	case "reduce-pollution", "stop-piracy", "stop-research":
		return duration == 20, nil
	default:
		return false, nil
	}
}

// Returns independently known applicable bonus occurrences plus completeness.
// Caller owns the actual source clock. Missing baseline/start remains UNKNOWN,
// not a promise-age guess from compatibility logical years.
func nativeDiplomaticFollowThroughBonuses(s State, r *rules.RuntimeRules, actor, peer string, round int32) (int, bool, error) {
	count := 0
	complete := true
	check := func(kind string, p *NativeSourceAgreementClock) error {
		if p == nil {
			complete = false
			return nil
		}
		if err := validateNativeSourceAgreementClock(s, r, p, false); err != nil {
			return err
		}
		due, err := nativeSourceFollowThroughDue(kind, p.Start.Round, round)
		if err != nil {
			return err
		}
		if due {
			count++
		}
		return nil
	}
	if s.DiplomaticProtocol == nil || s.DiplomaticProtocol.Commitments == nil || r == nil || r.NativeDiplomaticTermsVersion != rules.NativeDiplomaticTermsVersion {
		complete = false
	} else {
		if err := validateNativeCommitments(s, r); err != nil {
			return 0, false, err
		}
		for _, promise := range s.DiplomaticProtocol.Commitments.Rows {
			kind := nativeCommitmentKind(promise.Term.Kind)
			if promise.EndedTurn != nil || promise.PromisorID != peer || promise.BeneficiaryID != actor || kind != "withdraw-troops" && kind != "reduce-pollution" && kind != "stop-piracy" {
				continue
			}
			if err := check(kind, promise.SourceClock); err != nil {
				return 0, false, err
			}
		}
	}
	if r == nil || r.ResearchStopsVersion != rules.OriginalResearchStopsVersion || s.ResearchStopsVersion != rules.OriginalResearchStopsVersion {
		complete = false
	} else {
		if relation := relationForPlayers(s, actor, peer); relation != nil {
			for _, stop := range relation.ResearchStops {
				if stop.EndedTurn == nil && stop.ResearcherID == peer && stop.PartnerID == actor {
					if err := check("stop-research", stop.SourceClock); err != nil {
						return 0, false, err
					}
				}
			}
		}
	}
	return count, complete, nil
}
