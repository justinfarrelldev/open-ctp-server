package diplomacy

import (
	"context"
	"fmt"
	"math"
)

type ViolationKind string

const (
	ViolationWithdraw           ViolationKind = "withdraw-troops"
	ViolationPiracy             ViolationKind = "stop-piracy"
	ViolationResearchStop       ViolationKind = "stop-research"
	ViolationPollutionReduction ViolationKind = "reduce-pollution"
	ViolationPeace              ViolationKind = "peace"
	ViolationCeasefire          ViolationKind = "ceasefire"
	ViolationTrade              ViolationKind = "trade-pact"
	ViolationMilitary           ViolationKind = "military-pact"
	ViolationPollution          ViolationKind = "pollution-pact"
	ViolationAlliance           ViolationKind = "alliance"
	ViolationResearch           ViolationKind = "research-pact"
)

type ViolationCosts struct {
	Regard, Trust int32
	TrustGlobal   bool
}
type ViolationTerm struct {
	Kind   ViolationKind
	Active bool
	Costs  *ViolationCosts
}
type ViolationWarFacts struct {
	Known, Active                     bool
	TurnsAtWar                        *int32
	SenderSlot                        *int
	PreemptivePolicyKnown             bool
	PreemptiveRegard, PreemptiveTrust *int32
}
type ViolationFacts struct {
	ActorSlot, ForeignerSlot int
	Round                    int64
	Terms                    []ViolationTerm
	// A frozen sequence cannot cross world-mutating SLIC. This supplied fact
	// must be proved from the actual pinned bodies at execution, not guessed
	// from names/absence or treated as actor/source/factory authority.
	MessagesWorldEffectsKnownAbsent bool
	War                             ViolationWarFacts
}

type ViolationOperationKind string

const (
	ViolationColdwarStamp   ViolationOperationKind = "coldwar-stamp"
	ViolationHotwarStamp    ViolationOperationKind = "hotwar-stamp"
	ViolationTrustMessage   ViolationOperationKind = "trust-message"
	ViolationTrustChange    ViolationOperationKind = "trust-change"
	ViolationRegardLog      ViolationOperationKind = "regard-log"
	ViolationRegardUpdate   ViolationOperationKind = "regard-update"
	ViolationCancelBoth     ViolationOperationKind = "cancel-both"
	ViolationDeclareWarCall ViolationOperationKind = "declare-war-call"
)

// Ordered mechanical data only. Returning a call operation never certifies its
// SLIC/DeclareWar body, current source handler, actor/work CAS or factory.
type ViolationOperation struct {
	Kind     ViolationOperationKind
	Term     ViolationKind
	Delta    int32
	Global   bool
	Text     string
	Category RegardCategory
	// ClockRound is current source time; EventTurn is the stored round+1.
	// Separate fields prevent a consumer from incrementing event time twice.
	ClockRound    int64
	EventTurn     int64
	EventDuration int64
}

type violationDefinition struct {
	children             []ViolationKind
	category             RegardCategory
	explanation, message string
}

func violationDefinitionFor(kind ViolationKind) (violationDefinition, bool) {
	d := violationDefinition{category: RegardDiplomacy}
	switch kind {
	case ViolationWithdraw:
		d.explanation = "REGARD_EVENT_WITHDRAW_TROOPS_VIOLATION"
		d.message = "TrustLossFailToWithdraw"
	case ViolationPiracy:
		d.explanation = "REGARD_EVENT_VIOLATED_STOP_PIRACY"
		d.message = "TrustLossFailToStopPiracy"
		d.children = []ViolationKind{ViolationMilitary, ViolationResearch, ViolationTrade}
	case ViolationResearchStop:
		d.explanation = "REGARD_EVENT_STOP_RESEARCH_VIOLATION"
		d.message = "TrustLossViolatedResearchPact"
	case ViolationPollutionReduction:
		d.explanation = "REGARD_EVENT_PROPOSAL_REDUCE_POLLUTION"
		d.message = "TrustLossViolatedPollutionPact"
	case ViolationPeace:
		d.category = RegardMilitarySafety
		d.explanation = "REGARD_EVENT_UNPROVOKED_ATTACK"
		d.message = "TrustLossViolatedPeaceTreaty"
	case ViolationCeasefire:
		d.category = RegardMilitarySafety
		d.explanation = "REGARD_EVENT_UNPROVOKED_ATTACK"
		d.message = "TrustLossViolatedCeaseFire"
		d.children = []ViolationKind{ViolationWithdraw, ViolationPeace, ViolationAlliance, ViolationMilitary, ViolationTrade, ViolationResearch, ViolationPollution}
	case ViolationTrade:
		d.explanation = "REGARD_EVENT_VIOLATE_TRADE_PACT"
		d.message = "TrustLossViolatedTradePact"
		d.children = []ViolationKind{ViolationAlliance}
	case ViolationMilitary:
		d.explanation = "REGARD_EVENT_VIOLATED_MILITARY_PACT"
		d.message = "TrustLossViolatedMilitaryPact"
	case ViolationPollution:
		d.explanation = "REGARD_EVENT_VIOLATED_POLLUTION_PACT"
		d.message = "TrustLossViolatedPollutionPact"
	case ViolationAlliance:
		d.explanation = "REGARD_EVENT_VIOLATED_ALLIANCE"
		d.message = "TrustLossViolatedAlliance"
	case ViolationResearch:
		d.explanation = "REGARD_EVENT_VIOLATED_RESEACH_PACT"
		d.message = "TrustLossViolatedResearchPact"
	default:
		return violationDefinition{}, false
	}
	return d, true
}

// PlanViolationEvent ports Diplomat::LogViolationEvent's ordered mechanics.
// It owns all facts before borrowed cancellation callbacks. Inactive/missing
// agreements are distinct: every visited term needs a known row, and only an
// ACTIVE violation needs its complete defined costs (AI-106). Cancellation is
// applied to the private live fact set immediately so recursive calls cannot
// penalize an alliance already cancelled earlier. Returned operations are NOT
// proof that messages, trust/regard, cancellation or DeclareWar executed.
func PlanViolationEvent(ctx context.Context, kind ViolationKind, facts ViolationFacts) ([]ViolationOperation, error) {
	if ctx == nil {
		return nil, fmt.Errorf("violation planning requires context")
	}
	if facts.ActorSlot < 0 || facts.ActorSlot >= 32 || facts.ForeignerSlot < 0 || facts.ForeignerSlot >= 32 {
		return nil, fmt.Errorf("invalid violation source slot")
	}
	// Source0 returns before policy/proposal/clock reads, not an invented policy0.
	if facts.ActorSlot == 0 || facts.ForeignerSlot == 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return []ViolationOperation{}, nil
	}
	if facts.ActorSlot == facts.ForeignerSlot || len(facts.Terms) > 11 || facts.Round < 0 || facts.Round >= math.MaxInt32 {
		return nil, fmt.Errorf("invalid violation facts/bounds")
	}
	terms := make(map[ViolationKind]ViolationTerm, len(facts.Terms))
	for _, term := range facts.Terms {
		if _, known := violationDefinitionFor(term.Kind); !known {
			return nil, fmt.Errorf("unknown violation term")
		}
		if _, duplicate := terms[term.Kind]; duplicate {
			return nil, fmt.Errorf("duplicate violation term")
		}
		if term.Costs != nil {
			copy := *term.Costs
			term.Costs = &copy
		}
		terms[term.Kind] = term
	}
	if facts.War.TurnsAtWar != nil {
		v := *facts.War.TurnsAtWar
		facts.War.TurnsAtWar = &v
	}
	if facts.War.SenderSlot != nil {
		v := *facts.War.SenderSlot
		facts.War.SenderSlot = &v
	}
	if facts.War.PreemptiveRegard != nil {
		v := *facts.War.PreemptiveRegard
		facts.War.PreemptiveRegard = &v
	}
	if facts.War.PreemptiveTrust != nil {
		v := *facts.War.PreemptiveTrust
		facts.War.PreemptiveTrust = &v
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	operations := []ViolationOperation{}
	emit := func(op ViolationOperation) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(operations) >= 128 {
			return fmt.Errorf("violation operation bound exceeded")
		}
		operations = append(operations, op)
		return nil
	}
	var visit func(ViolationKind, int) error
	visit = func(current ViolationKind, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > 3 {
			return fmt.Errorf("violation recursion bound exceeded")
		}
		definition, known := violationDefinitionFor(current)
		if !known {
			return fmt.Errorf("unknown violation kind")
		}
		term, known := terms[current]
		if !known {
			return fmt.Errorf("violation agreement knownness unavailable: %s", current)
		}
		if current == ViolationPiracy {
			if err := emit(ViolationOperation{Kind: ViolationColdwarStamp, Term: current, ClockRound: facts.Round}); err != nil {
				return err
			}
		}
		for _, child := range definition.children {
			if err := visit(child, depth+1); err != nil {
				return err
			}
		}
		if current == ViolationCeasefire {
			if err := emit(ViolationOperation{Kind: ViolationHotwarStamp, Term: current, ClockRound: facts.Round}); err != nil {
				return err
			}
		}
		// Re-read the live local agreement AFTER recursion, never initial active bits.
		term = terms[current]
		if term.Active {
			if term.Costs == nil {
				return fmt.Errorf("AI-106: actual violation lacks defined cost getters")
			}
			cost := *term.Costs
			if cost.Trust != 0 {
				if !facts.MessagesWorldEffectsKnownAbsent {
					return fmt.Errorf("frozen violation sequence requires proved non-world-mutating messages")
				}
				if err := emit(ViolationOperation{Kind: ViolationTrustMessage, Term: current, Text: definition.message}); err != nil {
					return err
				}
			}
			if err := emit(ViolationOperation{Kind: ViolationTrustChange, Term: current, Delta: cost.Trust, Global: cost.TrustGlobal, Text: definition.explanation}); err != nil {
				return err
			}
			if err := emit(ViolationOperation{Kind: ViolationRegardLog, Term: current, Delta: cost.Regard, Category: definition.category, Text: definition.explanation, EventTurn: facts.Round + 1, EventDuration: -1}); err != nil {
				return err
			}
			if err := emit(ViolationOperation{Kind: ViolationRegardUpdate, Term: current}); err != nil {
				return err
			}
			if err := emit(ViolationOperation{Kind: ViolationCancelBoth, Term: current}); err != nil {
				return err
			}
			term.Active = false
			terms[current] = term
		}
		if current != ViolationCeasefire {
			return nil
		}
		if !facts.War.Known {
			return fmt.Errorf("violation war history unavailable")
		}
		preemptive := !facts.War.Active
		if facts.War.Active {
			if facts.War.TurnsAtWar == nil || *facts.War.TurnsAtWar < 0 {
				return fmt.Errorf("violation war age unavailable")
			}
			if *facts.War.TurnsAtWar == 0 {
				if facts.War.SenderSlot == nil || *facts.War.SenderSlot < 0 || *facts.War.SenderSlot >= 32 {
					return fmt.Errorf("violation declaration sender unavailable")
				}
				preemptive = *facts.War.SenderSlot != facts.ActorSlot
			}
		}
		if preemptive {
			if !facts.War.PreemptivePolicyKnown {
				return fmt.Errorf("preemptive attack policy unavailable")
			}
			if facts.War.PreemptiveRegard != nil {
				if err := emit(ViolationOperation{Kind: ViolationRegardLog, Term: current, Delta: *facts.War.PreemptiveRegard, Category: RegardMilitarySafety, Text: "REGARD_EVENT_UNPROVOKED_ATTACK", EventTurn: facts.Round + 1, EventDuration: -1}); err != nil {
					return err
				}
			}
			if facts.War.PreemptiveTrust != nil {
				if err := emit(ViolationOperation{Kind: ViolationTrustChange, Term: current, Delta: *facts.War.PreemptiveTrust, Global: true, Text: "Made preemptive attack without declaring war first."}); err != nil {
					return err
				}
			}
		}
		if !facts.War.Active {
			return emit(ViolationOperation{Kind: ViolationDeclareWarCall, Term: current})
		}
		return nil
	}
	if err := visit(kind, 0); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return operations, nil
}
