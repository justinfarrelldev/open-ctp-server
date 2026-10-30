package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestPreparedNativeResearchGoalsAllDBAliasesRetainFieldChronologyAndLinearSharedChains(t *testing.T) {
	const n = 25000
	minimum := 1
	r := rules.RuntimeRules{RandomPolicy: ctp2rng.Version, Constants: rules.RuntimeConstants{AdvanceChoicesMin: &minimum}, ResearchOffers: &rules.RuntimeResearchOfferPolicy{Version: rules.OriginalResearchOfferVersion, MinimumChoices: 1}}
	nation := Nation{ResearchOffers: &NativeResearchOfferCache{Version: NativeResearchOfferCacheVersion, Offered: make([]bool, n)}}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("A%05d", i)
		a := rules.RuntimeAdvanceDefinition{ID: id, SourceIndex: i + 1}
		if i != n-1 {
			a.Prerequisites = []string{fmt.Sprintf("A%05d", i+1)}
		}
		r.Advances = append(r.Advances, a)
	}
	nation.ResearchOffers.Offered[n-1] = true
	planner, err := prepareNativeResearchGoals(nation, r)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		next, err := planner.next(r.Advances[i].ID)
		if err != nil || next != "A24999" {
			t.Fatal("shared last-unmet chain route lost", i, next, err)
		}
	}
	if planner.visitedEdges > n {
		t.Fatal("all native DB goal advertisements rebuilt/reread shared chains", planner.visitedEdges)
	}
	// Known immediate offered first field must not read a later cyclic child.
	state := nativeResearchGoalFixture(t)
	rr := mustNativeGoalRules(t, state)
	owner := *nationForID(&state, "nation-a")
	prepared, err := prepareNativeResearchGoals(owner, rr)
	if err != nil {
		t.Fatal(err)
	}
	next, err := prepared.next("DIRECT")
	if err != nil || next != "Z" {
		t.Fatal("prepared source field order sorted/replaced first offered Z", next, err)
	}
}
