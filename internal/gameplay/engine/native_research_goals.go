package engine

import (
	"fmt"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

type nativeResearchGoalResult struct {
	advance string
	err     error
}
type nativeResearchGoalPlanner struct {
	definitions  map[string]rules.RuntimeAdvanceDefinition
	owned        map[string]bool
	offered      []bool
	results      map[string]nativeResearchGoalResult
	visitedEdges int
}

func prepareNativeResearchGoals(nation Nation, runtime rules.RuntimeRules) (*nativeResearchGoalPlanner, error) {
	if nation.ResearchOffers == nil || nation.ResearchOffers.Version != NativeResearchOfferCacheVersion || len(nation.ResearchOffers.Offered) != len(runtime.Advances) {
		return nil, fmt.Errorf("native research goal needs actual offered cache")
	}
	if err := rules.ValidateRuntimeResearchOfferPolicy(runtime); err != nil {
		return nil, err
	}
	planner := &nativeResearchGoalPlanner{definitions: make(map[string]rules.RuntimeAdvanceDefinition, len(runtime.Advances)), owned: make(map[string]bool, len(nation.Advances)), offered: nation.ResearchOffers.Offered, results: map[string]nativeResearchGoalResult{}}
	for _, advance := range runtime.Advances {
		if _, duplicate := planner.definitions[advance.ID]; duplicate {
			return nil, fmt.Errorf("duplicate native research goal record")
		}
		planner.definitions[advance.ID] = advance
	}
	for _, id := range nation.Advances {
		planner.owned[id] = true
	}
	return planner, nil
}
func (p *nativeResearchGoalPlanner) isOffered(a rules.RuntimeAdvanceDefinition) bool {
	index := a.SourceIndex - 1
	return index >= 0 && index < len(p.offered) && p.offered[index]
}

// Player::RecursivelyStartResearching scans immediate prerequisites IN FIELD
// ORDER, choosing the first offered one; otherwise follows ONLY LAST unowned,
// nonself prerequisite. It is not sorted DFS/BFS/shortest path. Memoization is
// observation-local: a canonical change always prepares a new planner. Across
// all DB/UI alias choices each followed record/field is read at most once.
func (p *nativeResearchGoalPlanner) next(goal string) (string, error) {
	path := []string{}
	seen := map[string]bool{}
	finish := func(result nativeResearchGoalResult) (string, error) {
		for _, id := range path {
			p.results[id] = result
		}
		return result.advance, result.err
	}
	current := goal
	work := 0
	for {
		if result, known := p.results[current]; known {
			return finish(result)
		}
		advance, known := p.definitions[current]
		if !known {
			return finish(nativeResearchGoalResult{err: fmt.Errorf("native research goal references unknown advance")})
		}
		if seen[current] {
			return finish(nativeResearchGoalResult{err: fmt.Errorf("cyclic native research goal")})
		}
		seen[current] = true
		path = append(path, current)
		if p.isOffered(advance) {
			return finish(nativeResearchGoalResult{advance: advance.ID})
		}
		last := ""
		for _, id := range advance.Prerequisites {
			p.visitedEdges++
			work++
			if work > rules.MaxResearchOfferPrerequisiteEdges {
				return "", fmt.Errorf("native research goal work exceeds bound")
			}
			if id == advance.ID || p.owned[id] {
				continue
			}
			prerequisite, known := p.definitions[id]
			if !known {
				return finish(nativeResearchGoalResult{err: fmt.Errorf("native research goal references unknown prerequisite")})
			}
			if p.isOffered(prerequisite) {
				return finish(nativeResearchGoalResult{advance: prerequisite.ID})
			}
			last = prerequisite.ID
		}
		if last == "" {
			return finish(nativeResearchGoalResult{})
		}
		current = last
	}
}

// Iterative bounded source route excludes AI-054 recursive cycle/stack hazards.
// No route is legitimate pending work, not an invented default/new permission.
func nativeResearchGoalNext(nation Nation, runtime rules.RuntimeRules, goal string) (string, error) {
	planner, err := prepareNativeResearchGoals(nation, runtime)
	if err != nil {
		return "", err
	}
	return planner.next(goal)
}
