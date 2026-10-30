package rules

import (
	"github.com/justinfarrelldev/open-ctp-server/internal/ctp2rng"
	"testing"
)

func TestNativeResearchAliasAdmissionRejectsAggregateBeyondPreparedGraphBound(t *testing.T) {
	r := settlementRuntimeFixture()
	r.ResearchGoalAliasesVersion = OriginalResearchGoalAliasesVersion
	r.ResearchCommandsVersion = OriginalResearchCommandsVersion
	r.RandomPolicy = ctp2rng.Version
	minimum := 0
	r.Constants.AdvanceChoicesMin = &minimum
	r.ResearchOffers = &RuntimeResearchOfferPolicy{Version: OriginalResearchOfferVersion, MinimumChoices: 0}
	r.Advances = []RuntimeAdvanceDefinition{{ID: "Z", SourceIndex: 1, Prerequisites: make([]string, MaxResearchOfferPrerequisiteEdges+1)}}
	if err := ValidateRuntimeResearchOfferPolicy(r); err == nil {
		t.Fatal("all-goal aliases admitted an unbounded aggregate source graph")
	}
}
func TestNativeResearchGoalAliasProfileSingleEnableSlotExactTypedRecords(t *testing.T) {
	r := settlementRuntimeFixture()
	r.ResearchGoalAliasesVersion = OriginalResearchGoalAliasesVersion
	if err := ValidateRuntimeResearchOfferPolicy(r); err == nil {
		t.Fatal("DB goal aliases activated without native research command/offering contract")
	}
	r.Units[0].Prerequisites = []string{"Z"}
	r.Production = []RuntimeProduction{{ID: "B", Kind: "building", Cost: 1, Prerequisites: []string{"A"}}, {ID: "W", Kind: "wonder", Cost: 1, Prerequisites: []string{"Z"}}}
	r.Governments = []RuntimeGovernmentDefinition{{ID: "G", EnableAdvanceID: "A"}}
	r.Advances = []RuntimeAdvanceDefinition{{ID: "A"}, {ID: "Z"}}
	for _, test := range []struct{ kind, id, want string }{{"unit", r.Units[0].ID, "Z"}, {"building", "B", "A"}, {"wonder", "W", "Z"}, {"government", "G", "A"}, {"advance", "Z", "Z"}} {
		got, err := ResolveResearchGoalAlias(r, test.kind, test.id)
		if err != nil || got != test.want {
			t.Fatal("source DB kind did not resolve exact enabling advance", test, got, err)
		}
	}
	for _, test := range []struct{ kind, id string }{{"wonder", "B"}, {"building", "W"}, {"unit", "missing"}, {"tile-improvement", "B"}, {"default", "A"}, {"advance", "missing"}, {"unit", ""}} {
		if _, err := ResolveResearchGoalAlias(r, test.kind, test.id); err == nil {
			t.Fatal("invalid/native ignored DB body became alias permission", test)
		}
	}
	r.Units[0].Prerequisites = []string{"Z", "A"}
	if _, err := ResolveResearchGoalAlias(r, "unit", r.Units[0].ID); err == nil {
		t.Fatal("arbitrary first prerequisite fabricated native EnableAdvance slot")
	}
	r.Units[0].Prerequisites = nil
	if _, err := ResolveResearchGoalAlias(r, "unit", r.Units[0].ID); err == nil {
		t.Fatal("no enabling advance became DB record0")
	}
}
