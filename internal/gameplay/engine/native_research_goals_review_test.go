package engine

import (
	"fmt"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestNativeResearchGoalMissingOfferMaskIsNotKnownNoRoute(t *testing.T) {
	state := nativeResearchGoalFixture(t)
	r := mustNativeGoalRules(t, state)
	owner := nationForID(&state, "nation-a")
	for _, kind := range []string{"mask", "version"} {
		copy := *owner
		copy.ResearchOffers = cloneNativeResearchOffers(owner.ResearchOffers)
		if kind == "mask" {
			copy.ResearchOffers.Offered = nil
		} else {
			copy.ResearchOffers.Version = "future"
		}
		if _, err := researchGoalNext(copy, r, "GOAL"); err == nil {
			t.Fatal("missing/unsupported native facts certified pending no-route", kind)
		}
	}
}
func TestNativeResearchGoalSourceSelfSkipAndBoundedDeepLastChain(t *testing.T) {
	state := nativeResearchGoalFixture(t)
	r := mustNativeGoalRules(t, state)
	owner := nationForID(&state, "nation-a")
	for i := range r.Advances {
		if r.Advances[i].ID == "GOAL" {
			r.Advances[i].Prerequisites = []string{"GOAL", "Z"}
		}
	}
	if next, err := researchGoalNext(*owner, r, "GOAL"); err != nil || next != "Z" {
		t.Fatal("native explicit self-prerequisite skip changed", next, err)
	}
	const n = 25000
	r.Advances = make([]rules.RuntimeAdvanceDefinition, n)
	copy := *owner
	copy.ResearchOffers = cloneNativeResearchOffers(owner.ResearchOffers)
	copy.ResearchOffers.Offered = make([]bool, n)
	copy.ResearchOffers.Ages = make([]uint16, n)
	copy.ResearchOffers.Offered[0] = true
	for i := range r.Advances {
		r.Advances[i] = rules.RuntimeAdvanceDefinition{ID: fmt.Sprint(i), SourceIndex: i + 1, Cost: 1}
		if i > 0 {
			r.Advances[i].Prerequisites = []string{fmt.Sprint(i - 1)}
		}
	}
	next, err := researchGoalNext(copy, r, fmt.Sprint(n-1))
	if err != nil || next != "0" {
		t.Fatal("deep native last-chain traversal recursed/changed order", next, err)
	}
}
