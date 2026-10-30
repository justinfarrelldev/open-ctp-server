package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type OriginalResearchPolicy struct {
	hash, personalityID string
	order               []string
	trust               retail.ResearchTrust
}

func (p *OriginalResearchPolicy) Order() []string {
	if p == nil {
		return nil
	}
	return append([]string{}, p.order...)
}
func (p *OriginalResearchPolicy) CatalogHash() string {
	if p == nil {
		return ""
	}
	return p.hash
}
func (p *OriginalResearchPolicy) PersonalityID() string {
	if p == nil {
		return ""
	}
	return p.personalityID
}

// CompileOriginalResearchPolicy follows strategy Research -> exact AdvanceList,
// retaining list order and bitset personality predicates (including absent-zero
// bits). A missing Research pointer means source no-change, NEVER record zero.
func CompileOriginalResearchPolicy(ctx context.Context, program *rules.OriginalAIProgram, strategy *rules.OriginalAIEffectiveRecord, personalityID string) (*OriginalResearchPolicy, error) {
	if ctx == nil || program == nil || strategy == nil {
		return nil, fmt.Errorf("research policy needs context/pinned program/active strategy")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strategy.CatalogHash() != program.ContentHash() {
		return nil, fmt.Errorf("foreign original research strategy")
	}
	record, known := program.Record("Personality", personalityID)
	if !known {
		return nil, fmt.Errorf("research personality unavailable")
	}
	has := originalPersonalityPredicate(record.Record)
	policy := &OriginalResearchPolicy{hash: program.ContentHash(), personalityID: record.Record.ID, trust: retail.ResearchTrust{Chaotic: has("Trustworthiness", "Chaotic"), Lawful: has("Trustworthiness", "Lawful")}}
	id, present := strategy.Scalar("Research")
	if !present {
		return policy, nil
	}
	list, known := program.Record("AdvanceList", id)
	if !known {
		return nil, fmt.Errorf("research advance list unavailable")
	}
	policy.order = append([]string{}, list.Record.Values("Advance")...)
	if len(policy.order) > rules.MaxResearchOfferAdvances {
		return nil, fmt.Errorf("source research list exceeds bound")
	}
	return policy, ctx.Err()
}

// This composed selector owns source static policy, not caller-supplied trust or
// mutable controller authority. Stop facts here are supplied source fixtures;
// this does not assert an actual retained agreement producer exists.
func SelectOriginalResearch(ctx context.Context, policy *OriginalResearchPolicy, facts []retail.ResearchAdvance, stops []retail.ResearchStop) (string, error) {
	if ctx == nil || policy == nil {
		return "", fmt.Errorf("research selection needs context/pinned policy")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	choice, err := retail.SelectResearch(policy.order, facts, stops, policy.trust)
	if err != nil {
		return "", err
	}
	return choice, ctx.Err()
}

type OwnedResearchDecision struct {
	Known                bool
	AdvanceID            string
	Command              *Candidate
	StopsRequired        bool
	PartnerOrderRequired bool
}

// PlanOwnedResearch uses ACTUAL owner-native offered bits, not manual Available,
// tree costs, hidden advances or reconstructed ages. Chaotic source personality
// selects the first offered preference regardless of stop agreements. Other
// personalities need actual stop-history production before a positive choice;
// missing unsupported agreement state is NOT an empty stop matrix. No-choice
// remains independently knowable and never triggers invented science-tax zero.
func PlanOwnedResearch(ctx context.Context, input ControllerInput, policy *OriginalResearchPolicy) (OwnedResearchDecision, error) {
	var zero OwnedResearchDecision
	if err := validateOwnedTransportInput(ctx, input); err != nil {
		return zero, err
	}
	if policy == nil || policy.CatalogHash() != input.CatalogHash {
		return zero, fmt.Errorf("foreign original research policy")
	}
	p := input.Projection
	if p.Contract == nil || p.Contract.Version != 2 {
		return zero, nil
	}
	if len(policy.order) == 0 {
		return OwnedResearchDecision{Known: true}, nil
	}
	if p.Research == nil || p.Research.NativeOffers == nil {
		return zero, nil
	}
	cache := p.Research.NativeOffers
	n := len(p.Rules.Advances)
	if cache.Version != engine.NativeResearchOfferCacheVersion || n == 0 || n > rules.MaxResearchOfferAdvances || len(cache.Offered) != n {
		return zero, fmt.Errorf("unsupported/incomplete own native research mask")
	}
	ordinals := make([]bool, n)
	byID := make(map[string]bool, n)
	facts := make([]retail.ResearchAdvance, 0, n)
	for _, advance := range p.Rules.Advances {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		id := strings.ToLower(advance.ID)
		if !ownObservationID(advance.ID) || byID[id] || advance.SourceIndex < 1 || advance.SourceIndex > n || ordinals[advance.SourceIndex-1] {
			return zero, fmt.Errorf("own research mask lost original DB binding")
		}
		byID[id] = true
		ordinals[advance.SourceIndex-1] = true
		facts = append(facts, retail.ResearchAdvance{ID: advance.ID, Researchable: cache.Offered[advance.SourceIndex-1]})
	}
	// Full reference closure must match the pinned rule DB even when later list
	// entries are not evaluated. An irrelevant unknown agreement cannot do that.
	for _, id := range policy.order {
		if !byID[strings.ToLower(id)] {
			return zero, fmt.Errorf("source research list references missing pinned advance")
		}
	}
	first, err := SelectOriginalResearch(ctx, policy, facts, nil)
	if err != nil {
		return zero, err
	}
	if first == "" {
		return OwnedResearchDecision{Known: true}, nil
	}
	if !policy.trust.Chaotic {
		choice, known, needsOrder, err := observedResearchStopChoice(ctx, input, policy, facts)
		if err != nil {
			return zero, err
		}
		if !known {
			return OwnedResearchDecision{StopsRequired: !needsOrder, PartnerOrderRequired: needsOrder}, nil
		}
		first = choice
		if first == "" {
			return OwnedResearchDecision{Known: true}, nil
		}
	}
	if first == p.Research.TargetID {
		return OwnedResearchDecision{Known: true, AdvanceID: first}, nil
	}
	for _, action := range p.LegalActions {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if action.Command != engine.CommandSetResearch || action.TargetID != first {
			continue
		}
		var body struct {
			AdvanceID string `json:"advance_id"`
		}
		if err := decodeStrictControllerJSON(action.Payload, &body); err != nil || body.AdvanceID != first || action.EntityID != p.ViewerPlayerID {
			return zero, fmt.Errorf("ordinary research action lost actor/advance/body binding")
		}
		return OwnedResearchDecision{Known: true, AdvanceID: first, Command: &Candidate{Type: engine.CommandSetResearch, EntityID: action.EntityID, TargetID: first, Payload: append(json.RawMessage(nil), action.Payload...)}}, nil
	}
	return zero, nil
}
