package retail

import (
	"context"
	"math"
	"reflect"
	"testing"
)

// Governor::PlaceTileImprovements: top MaxEval by utility; strict spent+cost <
// (materials-reserve); stop at FIRST unaffordable, do not skip to cheap tail.
func TestPublicWorksNativeStrictPrefixAndSafePartialSortBounds(t *testing.T) {
	goals := []PublicWorksGoal{{TileID: "cheap-tail", ImprovementID: "farm", Utility: 1, Cost: 1}, {TileID: "expensive", ImprovementID: "mine", Utility: 2, Cost: 6}, {TileID: "first", ImprovementID: "road", Utility: 3, Cost: 4}}
	plan, err := SelectPublicWorks(context.Background(), goals, 11, 1, 2)
	if err != nil || plan.Spent != 4 || len(plan.Goals) != 1 || plan.Goals[0].TileID != "first" {
		t.Fatalf("strict native spend prefix: %+v/%v", plan, err)
	}
	// Native &vector[max_eval] must not form an invalid reference for empty/end.
	for _, count := range []int{0, 1, 3, 9} {
		p, err := SelectPublicWorks(context.Background(), goals, 100, 0, count)
		if err != nil || len(p.Goals) != min(count, 3) {
			t.Fatal("safe source MaxEval clamping", count, err)
		}
	}
	if _, err := SelectPublicWorks(context.Background(), nil, 0, 0, 0); err != nil {
		t.Fatal("empty native queue must be safe", err)
	}
	if _, err := SelectPublicWorks(context.Background(), goals, 10, 0, -1); err == nil {
		t.Fatal("negative source index admitted")
	}
	if _, err := SelectPublicWorks(context.Background(), goals, 10, -1, 3); err == nil {
		t.Fatal("negative reserve manufactured purchasing power")
	}
}
func TestPublicWorksDeterministicTiesDuplicatesAndCheckedCosts(t *testing.T) {
	goals := []PublicWorksGoal{{TileID: "Z", ImprovementID: "road", Utility: .5, Cost: 0}, {TileID: "A", ImprovementID: "farm", Utility: .5, Cost: 1}, {TileID: "Z", ImprovementID: "road", Utility: .5, Cost: 1}}
	copy := append([]PublicWorksGoal(nil), goals...)
	plan, err := SelectPublicWorks(context.Background(), goals, 5, 0, 2)
	if err != nil || !reflect.DeepEqual(plan.Goals, goals[:2]) || !reflect.DeepEqual(goals, copy) {
		t.Fatal("birth ties became lexical, deduplicated or mutated", err)
	}
	if p, err := SelectPublicWorks(context.Background(), goals[:1], 0, 0, 1); err != nil || len(p.Goals) != 0 {
		t.Fatal("zero cost at strict zero budget should not schedule", err)
	}
	for _, kind := range []string{"negative", "nan", "inf", "overflow"} {
		t.Run(kind, func(t *testing.T) {
			bad := append([]PublicWorksGoal(nil), goals...)
			switch kind {
			case "negative":
				bad[0].Cost = -1
			case "nan":
				bad[0].Utility = math.NaN()
			case "inf":
				bad[0].Utility = math.Inf(1)
			case "overflow":
				bad[0].Cost = 1
				bad[1].Cost = math.MaxInt64
			}
			if _, err := SelectPublicWorks(context.Background(), bad, math.MaxInt64, 0, 2); err == nil {
				t.Fatal("invalid/overflowing source public works input accepted")
			}
		})
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SelectPublicWorks(cancelled, goals, 10, 0, 3); err == nil {
		t.Fatal("cancelled governor work continued")
	}
}

// Governor::GetBestFoodProdGoldImprovement: existing ALL effect bonuses set
// floors, only non-auxiliary classes restrict candidates; forward strict > ties.
func TestNativeImprovementTypeSelectionUsesExistingBonusesClassAndFirstTie(t *testing.T) {
	effect := func(food, production, gold int64) *ImprovementYieldBonus {
		return &ImprovementYieldBonus{Food: food, Production: production, Gold: gold}
	}
	current := []ImprovementRecord{{ID: "old-farm", Class: 1, Effect: effect(3, 0, 0)}, {ID: "old-road", Class: 2, Auxiliary: true, Effect: effect(5, 0, 0)}}
	candidates := []ImprovementRecord{{ID: "wrong-class", Class: 2, CanCreate: true, Effect: effect(99, 99, 99)}, {ID: "same-floor", Class: 1, CanCreate: true, Effect: effect(5, 0, 0)}, {ID: "first", Class: 1, CanCreate: true, Effect: effect(6, 3, 0)}, {ID: "tie", Class: 1, CanCreate: true, Effect: effect(6, 3, 0)}, {ID: "gold", Class: 1, CanCreate: true, Effect: effect(0, 0, 4)}, {ID: "locked", Class: 1, Effect: effect(9, 9, 9)}}
	selected, err := SelectYieldImprovements(context.Background(), false, current, candidates)
	if err != nil || selected.Food != "first" || selected.Production != "first" || selected.Gold != "gold" {
		t.Fatalf("source best improvement: %+v/%v", selected, err)
	}
	city, err := SelectYieldImprovements(context.Background(), true, current, candidates)
	if err != nil || city != (YieldImprovementChoice{}) {
		t.Fatal("city center eligible for resource improvement", err)
	}
}
func TestNativeTileImprovementUtilityBranchThresholdsAndBonuses(t *testing.T) {
	policy := TileImprovementPolicy{Growth: 10, SmallCityGrowth: 20, Production: 30, LargeCityProduction: 40, Good: 5}
	base := TileImprovementFacts{Terrain: "normal", TerrainFoodRank: .5, TerrainProductionRank: .5, TerrainGoldRank: .75, GrowthRank: .1, ProductionRank: .9, CommerceRank: .5, HasGood: true, Best: YieldImprovementChoice{Food: "farm", Production: "mine", Gold: "market"}}
	selected, err := SelectTileImprovement(base, policy)
	if err != nil || selected.ID != "farm" || selected.Utility != 28 {
		t.Fatalf("food first: .5*10+.9*20+5 =28: %+v/%v", selected, err)
	}
	base.TerrainFoodRank = .2
	selected, err = SelectTileImprovement(base, policy)
	if err != nil || selected.ID != "mine" || selected.Utility != 56 {
		t.Fatalf("strict food .2 falls to .5*30+.9*40+5 =56: %+v/%v", selected, err)
	}
	base.TerrainProductionRank = .2
	selected, err = SelectTileImprovement(base, policy)
	if err != nil || selected.ID != "market" || selected.Utility != 63.5 {
		t.Fatal("commerce branch uses native production policy and terrain gold ratio", selected, err)
	}
	base.CommerceRank = .4
	base.HasGood = false
	base.Terrain = "desert"
	base.TerraformGrassland = ImprovementOffer{ID: "grassland", CanCreate: true}
	selected, err = SelectTileImprovement(base, policy)
	if err != nil || selected.ID != "grassland" || selected.Utility != 9 {
		t.Fatal("strict commerce .4 falls to desert growth terraform", selected, err)
	}
	base.Terrain = "swamp"
	base.TerraformHills = ImprovementOffer{ID: "hills", CanCreate: true}
	selected, err = SelectTileImprovement(base, policy)
	if err != nil || selected.ID != "hills" || math.Abs(selected.Utility-3) > 1e-12 {
		t.Fatal("swamp terraform uses 30*(1-.9)", selected, err)
	}
	base.Terrain = "dead"
	base.TerraformPlainsID = "plains"
	selected, err = SelectTileImprovement(base, policy)
	if err != nil || selected.ID != "plains" || selected.Utility != 9999 {
		t.Fatal("dead terrain native emergency priority", selected, err)
	}
}

// AI-017: native min_dist already contains a squared distance. Never square it
// again; a later16 must not displace earlier9. Disabled neighbors still qualify.
func TestNativeTileImprovementMissingPreferredTypeDoesNotFallThroughOrEvaluateUtility(t *testing.T) {
	for _, branch := range []string{"food", "production", "gold"} {
		t.Run(branch, func(t *testing.T) {
			f := TileImprovementFacts{Terrain: "desert", TerrainFoodRank: 2, TerrainProductionRank: .5, TerrainGoldRank: 2, CommerceRank: 1, TerraformGrassland: ImprovementOffer{ID: "tempting-fallback", CanCreate: true}}
			if branch != "food" {
				f.TerrainFoodRank = 0
				f.TerrainProductionRank = 2
			}
			if branch == "gold" {
				f.TerrainProductionRank = 0
			}
			choice, err := SelectTileImprovement(f, TileImprovementPolicy{Growth: math.MaxFloat64, Production: math.MaxFloat64})
			if err != nil || choice != (TileImprovementChoice{}) {
				t.Fatal("missing preferred record evaluated overflowing unused utility or fell through", choice, err)
			}
		})
	}
}

func TestNativeRoadNeighborSameUnitsFirstTieAndFractionalThreat(t *testing.T) {
	neighbor, err := SelectRoadNeighbor(context.Background(), "origin", 4, []RoadNeighbor{{ID: "first", Continent: 4, SquaredDistance: 9}, {ID: "farther", Continent: 4, SquaredDistance: 16}, {ID: "tie", Continent: 4, SquaredDistance: 9}, {ID: "water", Continent: 5, SquaredDistance: 1}})
	if err != nil || neighbor != "first" {
		t.Fatal("squared-again distance bug or first tie changed", neighbor, err)
	}
	path := []RoadPathPoint{{TileID: "start", RoadID: "wrong"}, {TileID: "mid", RoadID: "road"}, {TileID: "end", RoadID: "wrong"}}
	goals, err := RoadImprovementGoals(context.Background(), path, .25, 100)
	if err != nil || len(goals) != 1 || goals[0].TileID != "mid" || goals[0].Utility != 25 {
		t.Fatal("native path endpoints/threat-rank narrowing changed", goals, err)
	}
}
