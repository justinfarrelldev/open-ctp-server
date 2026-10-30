package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

// Player::RecursivelyStartResearching scans immediate prerequisites IN FIELD
// ORDER, choosing the first offered one; otherwise it follows ONLY the LAST
// unowned/nonself prerequisite. It is not sorted full-graph DFS/BFS/shortest path.
// Iteration/visited/work bounds exclude AI-054's recursive cycle/stack hazard.
// No-route is a legitimate pending goal, not an unavailable ID/default research.
func nativeResearchGoalNext(nation Nation, runtime rules.RuntimeRules, goal string) (string, error) {
	if nation.ResearchOffers == nil || nation.ResearchOffers.Version != NativeResearchOfferCacheVersion || len(nation.ResearchOffers.Offered) != len(runtime.Advances) {
		return "", fmt.Errorf("native research goal needs actual offered cache")
	}
	if err := rules.ValidateRuntimeResearchOfferPolicy(runtime); err != nil {
		return "", err
	}
	definitions := make(map[string]rules.RuntimeAdvanceDefinition, len(runtime.Advances))
	for _, advance := range runtime.Advances {
		if _, duplicate := definitions[advance.ID]; duplicate {
			return "", fmt.Errorf("duplicate native research goal record")
		}
		definitions[advance.ID] = advance
	}
	owned := make(map[string]bool, len(nation.Advances))
	for _, id := range nation.Advances {
		owned[id] = true
	}
	seen := map[string]bool{}
	work := 0
	offered := func(advance rules.RuntimeAdvanceDefinition) bool {
		index := advance.SourceIndex - 1
		return index >= 0 && index < len(nation.ResearchOffers.Offered) && nation.ResearchOffers.Offered[index]
	}
	current := goal
	for {
		advance, known := definitions[current]
		if !known {
			return "", fmt.Errorf("native research goal references unknown advance")
		}
		if seen[current] {
			return "", fmt.Errorf("cyclic native research goal")
		}
		seen[current] = true
		if offered(advance) {
			return advance.ID, nil
		}
		last := ""
		for _, id := range advance.Prerequisites {
			work++
			if work > rules.MaxResearchOfferPrerequisiteEdges {
				return "", fmt.Errorf("native research goal work exceeds bound")
			}
			if id == advance.ID || owned[id] {
				continue
			}
			prerequisite, known := definitions[id]
			if !known {
				return "", fmt.Errorf("native research goal references unknown prerequisite")
			}
			if offered(prerequisite) {
				return prerequisite.ID, nil
			}
			last = prerequisite.ID
		}
		if last == "" {
			return "", nil
		}
		current = last
	}
}
