package retail

import (
	"math"
	"reflect"
	"testing"
)

// Purpose: ComputeBestGovernment chooses first enabled/nonobsolete list member
// whose city limit is >= empire city count; rank, costs and alphabetical order
// do not replace original list preference. No selection is optional, not -1 DB
// indexing. Source: Governor::ComputeBestGovernment.
func TestGovernorGovernmentSourceOrder(t *testing.T) {
	facts := []GovernmentFact{{ID: "first", Enabled: false, CityLimit: 99}, {ID: "obsolete", Enabled: true, Obsolete: true, CityLimit: 99}, {ID: "small", Enabled: true, CityLimit: 2}, {ID: "equal", Enabled: true, CityLimit: 3}, {ID: "later", Enabled: true, CityLimit: 99}}
	order := []string{"first", "obsolete", "small", "equal", "later"}
	if got, err := SelectGovernment(order, facts, 3); err != nil || got != "equal" {
		t.Fatalf("government=%q %v", got, err)
	}
	if got, err := SelectGovernment(nil, facts, 3); err != nil || got != "" {
		t.Fatalf("empty government=%q %v", got, err)
	}
	if _, err := SelectGovernment([]string{"unknown"}, facts, 1); err == nil {
		t.Fatal("broken government reference accepted")
	}
	if _, err := SelectGovernment(order, facts, -1); err == nil {
		t.Fatal("negative city count accepted")
	}
}

// Purpose: source checks active stop-research agreements in PLAYER ordinal
// order and uses strict >20/>50 comparisons. In this exact if/else chain lawful
// duration 21 still falls through the generic >20 branch; do not invent a 50-turn
// lawful threshold. Invalid/unresearchable final candidates must never be chosen.
// Source: CtpAi::SetResearch; AI-003 is the explicit unavailable-result fix.
func TestGovernorResearchTrustAndDuration(t *testing.T) {
	facts := []ResearchAdvance{{ID: "blocked", Researchable: true}, {ID: "fallback", Researchable: true}, {ID: "unavailable"}}
	for _, tc := range []struct {
		name     string
		trust    ResearchTrust
		duration int
		want     string
	}{
		{"neutral20", ResearchTrust{}, 20, "fallback"}, {"neutral21", ResearchTrust{}, 21, "blocked"},
		{"chaotic0", ResearchTrust{Chaotic: true}, 0, "blocked"}, {"lawful20", ResearchTrust{Lawful: true}, 20, "fallback"},
		{"lawful21", ResearchTrust{Lawful: true}, 21, "blocked"}, {"lawful50", ResearchTrust{Lawful: true}, 50, "blocked"}, {"lawful51", ResearchTrust{Lawful: true}, 51, "blocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SelectResearch([]string{"blocked", "fallback"}, facts, []ResearchStop{{PartnerOrdinal: 2, AdvanceID: "blocked", Active: true, Duration: tc.duration}}, tc.trust)
			if err != nil || got != tc.want {
				t.Fatalf("research=%q %v want %q", got, err, tc.want)
			}
		})
	}
	stops := []ResearchStop{{PartnerOrdinal: 3, AdvanceID: "blocked", Active: true, Duration: 99}, {PartnerOrdinal: 1, AdvanceID: "blocked", Active: true, Duration: 0}}
	if got, err := SelectResearch([]string{"blocked", "fallback"}, facts, stops, ResearchTrust{}); err != nil || got != "fallback" {
		t.Fatalf("first partner order=%q %v", got, err)
	}
	for _, list := range [][]string{nil, {"unavailable"}} {
		if got, err := SelectResearch(list, facts, nil, ResearchTrust{}); err != nil || got != "" {
			t.Fatalf("unavailable research=%q %v", got, err)
		}
	}
}

func TestGovernorResearchAgreementGates(t *testing.T) {
	// Purpose: expired/nonactive, barbarian ordinal zero and other-advance
	// agreements do not prohibit a researchable candidate. Missing IDs fail closed.
	facts := []ResearchAdvance{{ID: "a", Researchable: true}, {ID: "b", Researchable: true}}
	for _, stop := range []ResearchStop{{PartnerOrdinal: 1, AdvanceID: "a", Active: false}, {PartnerOrdinal: 1, Active: false, Duration: -1}, {PartnerOrdinal: 0, Active: true}, {PartnerOrdinal: 0, AdvanceID: "a", Active: true}, {PartnerOrdinal: 1, AdvanceID: "b", Active: true}} {
		if got, err := SelectResearch([]string{"a", "b"}, facts, []ResearchStop{stop}, ResearchTrust{}); err != nil || got != "a" {
			t.Fatalf("agreement gate=%q %v", got, err)
		}
	}
	if got, err := SelectResearch([]string{"a"}, facts, []ResearchStop{{PartnerOrdinal: 1, AdvanceID: "a", Active: true, Duration: 1}}, ResearchTrust{}); err != nil || got != "" {
		t.Fatalf("all candidates agreement-blocked=%q %v", got, err)
	}
	if _, err := SelectResearch([]string{"missing"}, facts, nil, ResearchTrust{}); err == nil {
		t.Fatal("unknown research accepted")
	}
}

// Purpose: units scan their build list in REVERSE; buildings/wonders scan
// FORWARD. Wonder candidates already under construction by this actor are
// skipped; no global hidden-opponent construction census is supplied.
// Source: ComputeBestUnitType/GetNeededBuildingType/GetNeededWonderType.
func TestGovernorBuildListDirectionsAndAvailability(t *testing.T) {
	list := []string{"first", "middle", "last"}
	facts := []BuildAvailability{{ID: "first", Player: true, City: true}, {ID: "middle", Player: true, City: true, BeingBuilt: true}, {ID: "last", Player: true, City: false}}
	if got, err := SelectUnitBuild(list, facts, true); err != nil || got != "middle" {
		t.Fatalf("city unit=%q %v", got, err)
	}
	if got, err := SelectUnitBuild(list, facts, false); err != nil || got != "last" {
		t.Fatalf("empire unit=%q %v", got, err)
	}
	if got, err := SelectBuildingBuild(list, facts); err != nil || got != "first" {
		t.Fatalf("building=%q %v", got, err)
	}
	if got, err := SelectWonderBuild([]string{"middle", "first"}, facts); err != nil || got != "first" {
		t.Fatalf("wonder=%q %v", got, err)
	}
	if got, err := SelectWonderBuild([]string{"middle"}, facts); err != nil || got != "" {
		t.Fatalf("already building=%q %v", got, err)
	}
	if _, err := SelectUnitBuild([]string{"unknown"}, facts, true); err == nil {
		t.Fatal("unknown build-list record accepted")
	}
}

func TestGovernorReadinessHasNoInventedCostReduction(t *testing.T) {
	// Purpose: ComputeBestMilitaryReadiness's support-cost branch contains no
	// adjustment. Return configured level, not a new cost heuristic. An absent
	// strategy value must not reproduce its uninitialized local new_level.
	for _, level := range []int{0, 1, 2} {
		if got, err := SelectReadiness(&level); err != nil || got != level {
			t.Fatalf("readiness=%d %v", got, err)
		}
	}
	if _, err := SelectReadiness(nil); err == nil {
		t.Fatal("absent readiness invented a level")
	}
	invalid := 3
	if _, err := SelectReadiness(&invalid); err == nil {
		t.Fatal("invalid readiness accepted")
	}
}

// Purpose: SpendGoldToRushBuy uses turns + ceil(1-threatRank*bonus), ascending
// priority/native city ordinal, expenses*reserve truncated toward zero, and
// stops at the FIRST unaffordable entry instead of skipping to cheaper cities.
func TestGovernorRushBuyChronologyAndReserve(t *testing.T) {
	cities := []RushCity{{ID: "ordinary", Ordinal: 1, Turns: 3, ThreatRank: 0, Cost: 20}, {ID: "threatened", Ordinal: 2, Turns: 5, ThreatRank: 1, Cost: 60}, {ID: "one-turn", Ordinal: 0, Turns: 1, Cost: 0}}
	got, err := PlanRushBuys(RushBudget{Savings: 100, Expenses: []int64{10, 5}, ReservePercent: 0.5, ThreatBonus: 5}, cities)
	if err != nil || !reflect.DeepEqual(got, []string{"threatened", "ordinary"}) {
		t.Fatalf("rush order=%v %v", got, err)
	}
	// 15*.5 truncates to 7: available 93, first cost 94 fails and cheap second
	// must NOT be bought. This distinguishes break from continue.
	cities[1].Cost = 94
	got, err = PlanRushBuys(RushBudget{Savings: 100, Expenses: []int64{10, 5}, ReservePercent: 0.5, ThreatBonus: 5}, cities)
	if err != nil || len(got) != 0 {
		t.Fatalf("first unaffordable did not stop=%v %v", got, err)
	}
	cities = []RushCity{{ID: "late", Ordinal: 9, Turns: 2, Cost: 1}, {ID: "early", Ordinal: 1, Turns: 2, Cost: 1}}
	got, err = PlanRushBuys(RushBudget{Savings: 1}, cities)
	if err != nil || !reflect.DeepEqual(got, []string{"early"}) {
		t.Fatalf("native ordinal tie=%v %v", got, err)
	}
}

func TestGovernorRushBuyRejectsNonfiniteAndOverflow(t *testing.T) {
	// Purpose: unsafe numeric conversion must not generate an affordable-looking
	// command or a gold grant. These are invalid-data errors, not new rankings.
	for _, budget := range []RushBudget{{Savings: 1, ReservePercent: math.Inf(1)}, {Savings: 1, ReservePercent: math.NaN()}, {Savings: 1, Expenses: []int64{math.MaxInt64, 1}}, {Savings: 1, Expenses: []int64{100}, ReservePercent: 1e100}} {
		if _, err := PlanRushBuys(budget, nil); err == nil {
			t.Fatal("unsafe budget accepted")
		}
	}
	if _, err := PlanRushBuys(RushBudget{Savings: 1}, []RushCity{{ID: "c", Turns: 2, Cost: -1}}); err == nil {
		t.Fatal("negative authoritative quote accepted")
	}
}
