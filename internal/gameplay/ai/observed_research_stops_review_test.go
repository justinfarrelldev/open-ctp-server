package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestObservedResearchStopsDoNotFabricateNativePartnerOrder(t *testing.T) {
	state, policy := observedResearchStopsFixture(t)
	in := ownedRallyPassInput(t, state)
	// Supplied observation fixture: actual partner ORDER is absent, so every
	// possible first matching row must agree before the source choice is known.
	in.Projection.Turn = 22
	own := in.Projection.Diplomacy.OwnResearchStops
	own.Turn = 22
	own.Agreements = []engine.ResearchStopAgreement{{Version: rules.OriginalResearchStopsVersion, ResearcherID: "own", PartnerID: "enemy", AdvanceID: "Z", StartedTurn: 1}, {Version: rules.OriginalResearchStopsVersion, ResearcherID: "own", PartnerID: "other", AdvanceID: "Z", StartedTurn: 22}}
	mixed, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || mixed.Known || !mixed.PartnerOrderRequired || mixed.Command != nil {
		t.Fatal("lexical/guessed native partner order resolved conflicting first-stop outcomes", mixed, err)
	}
	own.Agreements[1].StartedTurn = 0
	equal, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !equal.Known || equal.AdvanceID != "Z" {
		t.Fatal("unread exact order blocked equivalent all-permitting native first rows", equal, err)
	}
	own.Agreements[0].StartedTurn = 22
	own.Agreements[1].StartedTurn = 22
	blocked, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !blocked.Known || blocked.AdvanceID != "A" {
		t.Fatal("all-blocking native rows did not skip candidate independently of order", blocked, err)
	}
}
func TestObservedResearchStopsRejectStaleForeignIncompleteRootAndUnusedCounterPromisesDoNotRestrict(t *testing.T) {
	for _, kind := range []string{"stale", "owner", "incomplete", "version", "profile", "foreign-row", "future"} {
		t.Run(kind, func(t *testing.T) {
			state, policy := observedResearchStopsFixture(t)
			in := ownedRallyPassInput(t, state)
			h := in.Projection.Diplomacy.OwnResearchStops
			switch kind {
			case "stale":
				h.Revision++
			case "owner":
				h.PlayerID = "enemy"
			case "incomplete":
				h.Complete = false
			case "version":
				h.Version = "future"
			case "profile":
				in.Projection.Rules.ResearchStopsVersion = ""
			case "foreign-row":
				h.Agreements = []engine.ResearchStopAgreement{{Version: rules.OriginalResearchStopsVersion, ResearcherID: "enemy", PartnerID: "other", AdvanceID: "Z", StartedTurn: 1}}
			case "future":
				h.Agreements = []engine.ResearchStopAgreement{{Version: rules.OriginalResearchStopsVersion, ResearcherID: "own", PartnerID: "enemy", AdvanceID: "Z", StartedTurn: in.Projection.Turn + 1}}
			}
			if _, err := PlanOwnedResearch(context.Background(), in, policy); err == nil {
				t.Fatal("unbound/missing native research stop authority admitted", kind)
			}
		})
	}
	state, policy := observedResearchStopsFixture(t)
	in := ownedRallyPassInput(t, state)
	in.Projection.Diplomacy.OwnResearchStops.Agreements = []engine.ResearchStopAgreement{{Version: rules.OriginalResearchStopsVersion, ResearcherID: "enemy", PartnerID: "own", AdvanceID: "Z", StartedTurn: 1}}
	choice, err := PlanOwnedResearch(context.Background(), in, policy)
	if err != nil || !choice.Known || choice.AdvanceID != "Z" {
		t.Fatal("counterpart promise was substituted for own OFFER restriction", choice, err)
	}
}
