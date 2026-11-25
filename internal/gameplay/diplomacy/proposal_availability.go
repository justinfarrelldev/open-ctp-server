package diplomacy

import (
	"context"
	"fmt"
	"math"
)

type OriginalProposalEvent string

const (
	OriginalFearMotivation     OriginalProposalEvent = "fear-motivation"
	OriginalDesireMotivation   OriginalProposalEvent = "desire-motivation"
	OriginalReactionMotivation OriginalProposalEvent = "reaction-motivation"
)

type OriginalProposalAvailability string

const (
	OriginalProposalAbsent      OriginalProposalAvailability = "absent"
	OriginalProposalUnavailable OriginalProposalAvailability = "unavailable"
	OriginalProposalPresent     OriginalProposalAvailability = "present"
)

// Exact source callback names preserve registration discoverability. Availability
// concerns candidate effects only: it cannot reconstruct unknown motivation
// order/count, create iterators, or authorize callbacks or ordinary commands.
type OriginalProposalCallbackAssessment struct {
	Callback     string
	Availability OriginalProposalAvailability
	Reason       string
	Candidate    *OriginalProposalCandidate
}

// A considered proposal's type and arbitration weight; no send authority.
type OriginalProposalCandidate struct {
	Kind, SecondKind string
	Priority         int64
	Tone             string
}
type OriginalProposalAssessment struct {
	PreCallbacks    []OriginalProposalCallbackAssessment
	PrimaryCallback string
	AllAbsent       bool
}

// These are owned/pinned or authorized exact inputs, never a foreign census.
// Estimated predicates cannot prove absence. Missing priority getters remain nil;
// a priority must already include the pinned InvalidNewProposal result.
type OriginalProposalAvailabilityFacts struct {
	Personality                                         *DiplomaticPersonality
	Income                                              *int64
	IncomeEstimated                                     bool
	EffectiveColdwar, EffectiveNeutral                  DiplomaticDecision
	PublicAtLeastColdwar, WarDesire                     DiplomaticDecision
	AtWar, HasEmbassy, BorderIncursion, ReceiverEmbargo DiplomaticDecision
	EndEmbargoTimeout                                   DiplomaticDecision
	MapExchange                                         *OriginalMapExchangeFacts
	Peace                                               *OriginalPeaceProposalFacts
	SendPriorities                                      map[string]*int64
}

// These are the sender's perceptions and directional proposal history. A nil
// duration is unknown; -1 is the original known-no-agreement sentinel.
type OriginalMapExchangeFacts struct {
	TrustAtLeastNeutral, PublicAboveColdwar, TimedOut DiplomaticDecision
	RequestDuration, WantMapTurns                     *int64
}

// Absolute LastIncursion differs from elapsed attack ages. The raw history
// must be produced independently; nil means UNKNOWN, not a source sentinel.
type OriginalPeaceProposalFacts struct {
	HotwarAge, ColdwarAge, LastIncursion, Round, Trust *int64
	TimedOut                                           DiplomaticDecision
}

// nproposalevent.cpp2343–2474 registers PRE callbacks; equal-priority insertion
// executes them in reverse registration order. Function presence alone is not a
// registration: MilitaryPact is absent; RequestAdvance/PollutionPact are FEAR.
func originalProposalCallbacks(event OriginalProposalEvent) ([]string, string, error) {
	switch event {
	case OriginalFearMotivation:
		return []string{"RequestAdvance_NewProposalEvent", "PollutionPact_NewProposalEvent", "HonorPollutionAgreement_NewProposalEvent", "ReducePollution_NewProposalEvent", "CeaseFire_NewProposalEvent", "ReduceWeapons_NewProposalEvent", "StopResearch_NewProposalEvent", "StopPiracy_NewProposalEvent", "Scenario_NewProposalEvent"}, "", nil
	case OriginalDesireMotivation:
		return []string{"RequestEndEmbargo_NewProposalEvent", "RequestHonorMilitaryAgeement_NewProposalEvent", "RequestCity_NewProposalEvent", "BreakAgreementWithEnemy_NewProposalEvent", "RequestTribute_NewProposalEvent", "BlackmailGold_NewProposalEvent", "BegForGold_NewProposalEvent", "MakePeace_NewProposalEvent", "ExchangeMaps_NewProposalEvent", "ResearchPact_NewProposalEvent", "TradePact_NewProposalEvent", "Alliance_NewProposalEvent", "Scenario_NewProposalEvent"}, "", nil
	case OriginalReactionMotivation:
		return []string{"LeaveOurBorders_NewProposalEvent"}, "NewProposalEvent", nil
	default:
		return nil, "", fmt.Errorf("unknown original proposal event")
	}
}

func originalProposalMotivationMatches(callback string, kind DiplomaticMotivationKind) bool {
	switch callback {
	case "RequestAdvance_NewProposalEvent", "ReduceWeapons_NewProposalEvent", "StopResearch_NewProposalEvent":
		return kind == MotivationFearScienceRank
	case "PollutionPact_NewProposalEvent", "HonorPollutionAgreement_NewProposalEvent", "ReducePollution_NewProposalEvent":
		return kind == MotivationFearPollution
	case "CeaseFire_NewProposalEvent":
		return kind == MotivationFearCityDefense || kind == MotivationFearMilitaryRank
	case "StopPiracy_NewProposalEvent":
		return kind == MotivationFearPiracy
	case "RequestEndEmbargo_NewProposalEvent":
		return kind == MotivationDesireGold
	case "RequestHonorMilitaryAgeement_NewProposalEvent", "BreakAgreementWithEnemy_NewProposalEvent":
		return kind == MotivationDesireEnlistFriend
	case "RequestCity_NewProposalEvent", "LeaveOurBorders_NewProposalEvent":
		return true
	case "RequestTribute_NewProposalEvent", "BegForGold_NewProposalEvent":
		return kind == MotivationDesireGold || kind == MotivationDesireEnlistFriend
	case "BlackmailGold_NewProposalEvent":
		return kind == MotivationDesireGold || kind == MotivationDesireAttack
	case "MakePeace_NewProposalEvent", "ExchangeMaps_NewProposalEvent", "ResearchPact_NewProposalEvent", "Alliance_NewProposalEvent":
		return kind == MotivationDesireMakeFriend
	case "Scenario_NewProposalEvent":
		return false // None of the current ten produced kinds is a scenario kind.
	case "TradePact_NewProposalEvent":
		return false // AI-060: impossible source MAKE_FRIEND || GOLD inequality.
	}
	return false
}

func validateOriginalProposalMotivation(event OriginalProposalEvent, kind DiplomaticMotivationKind) error {
	switch kind {
	case MotivationFearCityDefense, MotivationFearPiracy, MotivationFearScienceRank, MotivationFearMilitaryRank, MotivationFearTradeRank, MotivationFearPollution:
		if event == OriginalFearMotivation {
			return nil
		}
	case MotivationDesireGold, MotivationDesireMakeFriend, MotivationDesireEnlistFriend, MotivationDesireAttack:
		if event == OriginalDesireMotivation {
			return nil
		}
	case "":
		if event == OriginalReactionMotivation {
			return nil
		}
	}
	return fmt.Errorf("proposal event/motivation mismatch or unsupported motivation")
}

// AssessOriginalProposalCandidates walks registered PRE effects. An applicable
// recipe may be absent, unavailable, or considered; none implies a send or
// continuation. A separate PRIMARY must arbitrate the actual candidates.
func AssessOriginalProposalCandidates(ctx context.Context, event OriginalProposalEvent, kind DiplomaticMotivationKind, facts OriginalProposalAvailabilityFacts) (OriginalProposalAssessment, error) {
	var zero OriginalProposalAssessment
	if err := ValidateContext(ctx); err != nil {
		return zero, err
	}
	callbacks, primary, err := originalProposalCallbacks(event)
	if err != nil {
		return zero, err
	}
	if err := validateOriginalProposalMotivation(event, kind); err != nil {
		return zero, err
	}
	if facts.Income != nil && (*facts.Income < math.MinInt32 || *facts.Income > math.MaxInt32) {
		return zero, fmt.Errorf("proposal income exceeds source signed32")
	}
	for _, priority := range facts.SendPriorities {
		if priority != nil && (*priority < math.MinInt32 || *priority > math.MaxInt32) {
			return zero, fmt.Errorf("proposal priority exceeds source signed32")
		}
	}

	if m := facts.MapExchange; m != nil &&
		(m.RequestDuration != nil && (*m.RequestDuration < -1 || *m.RequestDuration > math.MaxInt32) ||
			m.WantMapTurns != nil && (*m.WantMapTurns < 0 || *m.WantMapTurns > math.MaxInt32)) {
		return zero, fmt.Errorf("invalid map agreement duration or timeout")
	}

	if p := facts.Peace; p != nil {
		for _, age := range []*int64{p.HotwarAge, p.ColdwarAge} {
			if age != nil && (*age < math.MinInt16 || *age > math.MaxInt16) {
				return zero, fmt.Errorf("peace attack age exceeds source signed16")
			}
		}
		if p.Round != nil && (*p.Round < 0 || *p.Round > math.MaxInt32) || p.LastIncursion != nil && (*p.LastIncursion < -1 || *p.LastIncursion > math.MaxInt32 || p.Round != nil && *p.LastIncursion > *p.Round) {
			return zero, fmt.Errorf("invalid peace incursion clock")
		}
		if err := ValidateDiplomaticRegard(p.Trust); err != nil {
			return zero, err
		}
	}

	result := OriginalProposalAssessment{PreCallbacks: make([]OriginalProposalCallbackAssessment, 0, len(callbacks)), PrimaryCallback: primary, AllAbsent: true}
	for _, callback := range callbacks {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		a := OriginalProposalCallbackAssessment{Callback: callback, Availability: OriginalProposalAbsent, Reason: "motivation-filter"}
		if originalProposalMotivationMatches(callback, kind) {
			a.Availability = OriginalProposalUnavailable
			a.Reason = originalProposalUnavailableInputs(callback)
			if reason := originalProposalAbsence(callback, kind, facts); reason != "" {
				a.Availability, a.Reason = OriginalProposalAbsent, reason
			} else if candidate, err := originalConsideredProposal(callback, facts); err != nil {
				return zero, err
			} else if candidate != nil {
				a.Availability, a.Reason, a.Candidate = OriginalProposalPresent, "", candidate
			}
		}
		if a.Availability != OriginalProposalAbsent {
			result.AllAbsent = false
		}
		result.PreCallbacks = append(result.PreCallbacks, a)
	}
	return result, nil
}

// ChooseOriginalProposalCandidate mirrors Foreigner::ConsiderNewProposal.
// Callers supply assessments in actual event order; a tie retains the first.
// Complete (nil, true) means no candidate; an unresolved PRE cannot prove a
// winner or an empty result. A returned value confers no ordinary permission.
func ChooseOriginalProposalCandidate(assessments ...OriginalProposalAssessment) (*OriginalProposalCandidate, bool) {
	best := OriginalProposalCandidate{Priority: -1} // s_badNewProposal
	for _, assessment := range assessments {
		for _, effect := range assessment.PreCallbacks {
			switch effect.Availability {
			case OriginalProposalAbsent:
				continue
			case OriginalProposalPresent:
				if effect.Candidate == nil {
					return nil, false
				}
				if effect.Candidate.Priority > best.Priority {
					best = *effect.Candidate
				}
			default:
				return nil, false
			}
		}
	}
	if best.Priority == -1 {
		return nil, true
	}
	return &best, true
}

func originalConsideredProposal(callback string, facts OriginalProposalAvailabilityFacts) (*OriginalProposalCandidate, error) {
	switch callback {
	case "RequestEndEmbargo_NewProposalEvent":
		if priority := facts.SendPriorities["PROPOSAL_REQUEST_END_EMBARGO"]; priority != nil && *priority > 0 &&
			originalProposalExact(facts.ReceiverEmbargo, true) && originalProposalExact(facts.AtWar, false) && originalProposalExact(facts.EndEmbargoTimeout, false) {
			return &OriginalProposalCandidate{Kind: "request-end-embargo", Priority: *priority, Tone: "equal"}, nil
		}
	case "MakePeace_NewProposalEvent":
		p, priority := facts.Peace, facts.SendPriorities["PROPOSAL_TREATY_PEACE"]
		if p != nil && priority != nil && *priority > 0 && originalProposalExact(facts.EffectiveNeutral, true) && originalProposalExact(facts.WarDesire, false) &&
			p.HotwarAge != nil && p.ColdwarAge != nil && p.LastIncursion != nil && p.Round != nil && p.Trust != nil && originalProposalExact(p.TimedOut, false) {
			return &OriginalProposalCandidate{Kind: "peace", Priority: *priority, Tone: "kind"}, nil
		}
	case "ExchangeMaps_NewProposalEvent":
		m := facts.MapExchange
		if m == nil || !originalProposalExact(m.TrustAtLeastNeutral, true) || !originalProposalExact(m.PublicAboveColdwar, true) ||
			!originalProposalExact(facts.AtWar, false) || !originalProposalExact(m.TimedOut, false) ||
			m.RequestDuration == nil || m.WantMapTurns == nil {
			return nil, nil
		}
		request, offer := facts.SendPriorities["PROPOSAL_REQUEST_MAP"], facts.SendPriorities["PROPOSAL_OFFER_MAP"]
		if request == nil || offer == nil {
			return nil, nil
		}
		// This callback averages both known signed priorities, even when one
		// getter returned -1. The separate arbitration applies the sentinel.
		sum := *request + *offer
		if sum < math.MinInt32 || sum > math.MaxInt32 {
			return nil, fmt.Errorf("map proposal priority sum exceeds source signed32")
		}
		return &OriginalProposalCandidate{Kind: "request-map", SecondKind: "offer-map", Priority: sum / 2, Tone: "equal"}, nil
	}
	return nil, nil
}

func originalProposalExact(value DiplomaticDecision, want bool) bool {
	return value.Known && !value.Estimated && value.Value == want
}

// Independent false conditions prove candidate-effect absence, not that the
// source can walk an unknown motivation list or read an unavailable getter.
func originalProposalAbsence(callback string, kind DiplomaticMotivationKind, f OriginalProposalAvailabilityFacts) string {
	zeroIncome := f.Income != nil && !f.IncomeEstimated && *f.Income == 0
	switch callback {
	case "BegForGold_NewProposalEvent":
		if zeroIncome {
			return "own income zero: five-times-income gold is nonpositive"
		}
	case "BlackmailGold_NewProposalEvent":
		if f.Personality != nil && !f.Personality.Aggressive && !f.Personality.Military {
			return "pinned personality is neither aggressive nor military"
		}
		if zeroIncome {
			return "own income zero: twice-income gold is nonpositive"
		}
	case "RequestTribute_NewProposalEvent":
		if kind == MotivationDesireGold && zeroIncome {
			return "own income zero: min(at-risk-value, income) gold is nonpositive"
		}
	case "RequestEndEmbargo_NewProposalEvent":
		if originalProposalExact(f.ReceiverEmbargo, false) {
			return "receiver has no actual embargo"
		}
		if originalProposalExact(f.AtWar, true) {
			return "pinned NoHotwar excludes an end-embargo request"
		}
		if priority := f.SendPriorities["PROPOSAL_REQUEST_END_EMBARGO"]; priority != nil && *priority <= 0 {
			return "actual pinned end-embargo send priority is nonpositive"
		}
		if originalProposalExact(f.EndEmbargoTimeout, true) {
			return "the previous end-embargo request is within its timeout"
		}
	case "ExchangeMaps_NewProposalEvent":
		if originalProposalExact(f.AtWar, true) {
			return "actual hotwar excludes map exchange"
		}
		if m := f.MapExchange; m != nil {
			switch {
			case originalProposalExact(m.TrustAtLeastNeutral, false):
				return "own trust below neutral"
			case originalProposalExact(m.PublicAboveColdwar, false):
				return "own public regard at or below coldwar"
			case originalProposalExact(m.TimedOut, true):
				return "within the sender's map proposal timeout"
			case m.RequestDuration != nil && *m.RequestDuration >= 0 && m.WantMapTurns != nil && *m.RequestDuration <= *m.WantMapTurns:
				return "current map request agreement has not aged beyond WantMapTurns"
			}
		}
	case "MakePeace_NewProposalEvent":
		if priority := f.SendPriorities["PROPOSAL_TREATY_PEACE"]; priority != nil && *priority <= 0 {
			return "actual pinned peace send priority is nonpositive"
		}
		if originalProposalExact(f.EffectiveNeutral, false) {
			return "effective neutral regard predicate is false"
		}
		if originalProposalExact(f.WarDesire, true) {
			return "own desire for war excludes peace"
		}
		if p := f.Peace; p != nil {
			switch {
			case p.HotwarAge != nil && *p.HotwarAge < 10:
				return "recent hotwar attack"
			case p.ColdwarAge != nil && *p.ColdwarAge < 5:
				return "recent coldwar attack"
			case p.LastIncursion != nil && p.Round != nil && *p.LastIncursion+20 < *p.Round:
				return "incursion age beyond the source peace window"
			case p.Trust != nil && *p.Trust < DiplomaticColdwarRegard:
				return "own trust below coldwar"
			case originalProposalExact(p.TimedOut, true):
				return "the previous peace proposal is within its timeout"
			}
		}
	case "ResearchPact_NewProposalEvent":
		if priority := f.SendPriorities["PROPOSAL_TREATY_RESEARCH_PACT"]; priority != nil && *priority <= 0 {
			return "actual pinned research pact send priority is nonpositive"
		}
	case "Alliance_NewProposalEvent":
		if priority := f.SendPriorities["PROPOSAL_TREATY_ALLIANCE"]; priority != nil && *priority <= 0 {
			return "actual pinned alliance send priority is nonpositive"
		}
	case "RequestCity_NewProposalEvent":
		if originalProposalExact(f.PublicAtLeastColdwar, true) {
			return "public regard is at least coldwar"
		}
		if originalProposalExact(f.AtWar, true) {
			return "actual hotwar excludes city extortion"
		}
		if originalProposalExact(f.WarDesire, false) {
			return "own war desire is false"
		}
	case "LeaveOurBorders_NewProposalEvent":
		if originalProposalExact(f.BorderIncursion, false) {
			return "no own observed border incursion"
		}
	case "CeaseFire_NewProposalEvent":
		if priority := f.SendPriorities["PROPOSAL_TREATY_CEASEFIRE"]; priority != nil && *priority <= 0 {
			return "actual pinned ceasefire send priority is nonpositive"
		}
	case "RequestAdvance_NewProposalEvent":
		if originalProposalExact(f.EffectiveNeutral, false) {
			return "effective neutral regard predicate is false"
		}
		if priority := f.SendPriorities["PROPOSAL_REQUEST_GIVE_ADVANCE"]; priority != nil && *priority < 0 {
			return "the exact pinned getter cannot beat the bad proposal sentinel"
		}
	case "StopResearch_NewProposalEvent":
		if originalProposalExact(f.EffectiveColdwar, false) {
			return "effective coldwar regard predicate is false"
		}
		if originalProposalExact(f.HasEmbassy, false) {
			return "sender has no actual embassy"
		}
	case "ReduceWeapons_NewProposalEvent":
		if originalProposalExact(f.EffectiveColdwar, false) {
			return "effective coldwar regard predicate is false"
		}
	}
	return ""
}

func originalProposalUnavailableInputs(callback string) string {
	switch callback {
	case "RequestAdvance_NewProposalEvent":
		return "authorized source knowledge ranks, desired advance disclosure, priority and timeout"
	case "ReduceWeapons_NewProposalEvent":
		return "authorized receiver specialized-weapons counts, source city counts, reduction, priority and timeout"
	case "CeaseFire_NewProposalEvent":
		return "source relative strength, own at-risk percentage, war desire, priority and timeout"
	case "BegForGold_NewProposalEvent", "BlackmailGold_NewProposalEvent", "RequestTribute_NewProposalEvent":
		return "exact gold recipe predicates, source relative strength, at-risk values, priority and timeout"
	default:
		return "source recipe inputs, priority and timeout not fully joined"
	}
}

// OriginalProposalCallbackOrder returns owned execution-order data, not event authority.
func OriginalProposalCallbackOrder(event OriginalProposalEvent) ([]string, string, error) {
	return originalProposalCallbacks(event)
}
