package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// No lexical/snapshot ordering is substituted for native foreigner slots. When
// all possible first matching promises produce the same stop predicate, that
// choice is independently known. Conflicting predicates need actual native
// partner order; do not invent a slot1 representative or assume no agreement.
func observedResearchStopChoice(ctx context.Context, input ControllerInput, policy *OriginalResearchPolicy, facts []retail.ResearchAdvance) (choice string, known, needsOrder bool, err error) {
	p := input.Projection
	if p.Diplomacy == nil || p.Diplomacy.OwnResearchStops == nil {
		return "", false, false, nil
	}
	history := p.Diplomacy.OwnResearchStops
	if p.Rules.ResearchStopsVersion != rules.OriginalResearchStopsVersion || history.Version != rules.OriginalResearchStopsVersion || !history.Complete || history.PlayerID != p.ViewerPlayerID || history.Revision != p.Revision || history.Turn != p.Turn || len(history.Agreements) > rules.MaxResearchOfferAdvances {
		return "", false, false, fmt.Errorf("unbound/incomplete own research stop observation")
	}
	available := make(map[string]bool, len(facts))
	records := make(map[string]bool, len(facts))
	for _, fact := range facts {
		key := strings.ToLower(fact.ID)
		records[key] = true
		available[key] = fact.Researchable
	}
	byAdvance := map[string][]bool{}
	seen := map[[2]string]bool{}
	for _, stop := range history.Agreements {
		if err := ctx.Err(); err != nil {
			return "", false, false, err
		}
		pair := [2]string{stop.ResearcherID, stop.PartnerID}
		if stop.Version != rules.OriginalResearchStopsVersion || !ownObservationID(stop.ResearcherID) || !ownObservationID(stop.PartnerID) || stop.ResearcherID == stop.PartnerID || stop.ResearcherID != p.ViewerPlayerID && stop.PartnerID != p.ViewerPlayerID || seen[pair] || !records[strings.ToLower(stop.AdvanceID)] || stop.StartedTurn < 0 || stop.StartedTurn > p.Turn || stop.EndedTurn != nil && (*stop.EndedTurn < stop.StartedTurn || *stop.EndedTurn > p.Turn) {
			return "", false, false, fmt.Errorf("invalid/foreign own research stop agreement")
		}
		seen[pair] = true
		if stop.ResearcherID != p.ViewerPlayerID || stop.EndedTurn != nil {
			continue
		}
		key := strings.ToLower(stop.AdvanceID)
		byAdvance[key] = append(byAdvance[key], retail.ResearchStopBlocks(policy.trust, p.Turn-stop.StartedTurn))
	}
	for _, id := range policy.order {
		if err := ctx.Err(); err != nil {
			return "", false, false, err
		}
		key := strings.ToLower(id)
		if !available[key] {
			continue
		}
		outcomes := byAdvance[key]
		if len(outcomes) == 0 {
			return id, true, false, nil
		}
		blocks := outcomes[0]
		for _, other := range outcomes[1:] {
			if other != blocks {
				return "", false, true, nil
			}
		}
		if !blocks {
			return id, true, false, nil
		}
	}
	return "", true, false, nil
}
