package retail

import (
	"math"
	"reflect"
	"testing"
)

func sliderEconomyFixture() (EmpireSliderEconomy, SliderEconomyPolicy) {
	return EmpireSliderEconomy{PlayerID: "own", Treasury: 100, FranchiseProduction: 2, ReadinessCost: 12, BuildingUpkeep: 5, Cities: []SliderCityEconomy{
		{ID: "first", OwnerID: "own", NetProduction: 7, GrossGold: 40, NetGold: 30, WagesNeeded: 5, NetFood: 0, Happiness: 73},
		{ID: "second", OwnerID: "own", NetProduction: 3, GrossGold: 20, NetGold: 10, WagesNeeded: 5, NetFood: 2, Happiness: 75},
	}}, SliderEconomyPolicy{MinimumHappiness: 73, MaximumWagePercent: .25, DeficitSpending: .1}
}
func TestAssessSliderEconomySourceGates(t *testing.T) {
	// Source: Governor::TestSliderSettings. Net production includes franchise
	// production; readiness/happiness/food/wage equality all pass. Food/happiness
	// are individual-city requirements, not averages that hide a starving city.
	input, policy := sliderEconomyFixture()
	original := append([]SliderCityEconomy(nil), input.Cities...)
	assessment, err := AssessSliderEconomy(input, policy)
	if err != nil {
		t.Fatal(err)
	}
	if assessment.Tests != (SliderTests{true, true, true, true}) || assessment.NetProduction != 12 || assessment.GoldCosts != 15 || assessment.GoldDelta != 25 || assessment.ProjectedGold != 125 {
		t.Fatalf("assessment=%+v", assessment)
	}
	if !reflect.DeepEqual(input.Cities, original) {
		t.Fatal("assessment mutated city facts")
	}
	for _, tc := range []struct {
		name   string
		change func(*EmpireSliderEconomy)
		want   SliderTests
	}{
		{"readiness", func(e *EmpireSliderEconomy) { e.FranchiseProduction = 1 }, SliderTests{false, true, true, true}},
		{"local-food", func(e *EmpireSliderEconomy) { e.Cities[0].NetFood = -1; e.Cities[1].NetFood = 1000 }, SliderTests{true, true, false, true}},
		{"local-happiness", func(e *EmpireSliderEconomy) { e.Cities[0].Happiness = 72.99; e.Cities[1].Happiness = 1000 }, SliderTests{true, true, true, false}},
		{"wage-ratio", func(e *EmpireSliderEconomy) { e.Cities[0].WagesNeeded = 11 }, SliderTests{true, false, true, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, p := sliderEconomyFixture()
			tc.change(&e)
			got, err := AssessSliderEconomy(e, p)
			if err != nil || got.Tests != tc.want {
				t.Fatalf("assessment=%+v %v", got, err)
			}
		})
	}
}
func TestAssessSliderEconomyCorrectsReversedDeficitAndInsolvency(t *testing.T) {
	// AI-015. strategy.cdb: DeficitSpending is the maximum fraction of savings
	// spent each turn. Source's surplus > -savings*fraction reverses this gate;
	// its solvent-only condition also skips the bankrupt case. Net income, not
	// gross pre-crime gold, must fund actual wages/upkeep.
	for _, tc := range []struct {
		name                                string
		treasury, gross, net, wages, upkeep int64
		fraction                            float64
		want                                bool
		delta, projected                    int64
	}{
		{"small-deficit", 100, 20, 20, 0, 29, .1, true, -9, 91},
		{"equal-deficit", 100, 20, 20, 0, 30, .1, true, -10, 90},
		{"excess-deficit", 100, 20, 20, 0, 31, .1, false, -11, 89},
		{"unaffordable", 5, 20, 20, 0, 30, 1, false, -10, -5},
		{"exactly-solvent", 10, 20, 20, 0, 30, 1, true, -10, 0},
		{"gross-is-not-spendable", 100, 100, 0, 10, 0, .05, false, -10, 90},
		{"binary-fraction-boundary", 100, 20, 20, 0, 50, .3, true, -30, 70},
		{"surplus", 0, 20, 20, 0, 19, 0, true, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			facts := EmpireSliderEconomy{PlayerID: "own", Treasury: tc.treasury, BuildingUpkeep: tc.upkeep, Cities: []SliderCityEconomy{{ID: "city", OwnerID: "own", GrossGold: tc.gross, NetGold: tc.net, WagesNeeded: tc.wages}}}
			policy := SliderEconomyPolicy{MaximumWagePercent: 1, DeficitSpending: tc.fraction}
			got, err := AssessSliderEconomy(facts, policy)
			if err != nil || got.Tests.Gold != tc.want || got.GoldDelta != tc.delta || got.ProjectedGold != tc.projected {
				t.Fatalf("assessment=%+v %v", got, err)
			}
		})
	}
}
func TestAssessSliderEconomyWageBoundaryAndNegativeTrade(t *testing.T) {
	// Review: retain source double division at a representable policy boundary;
	// don't replace it with an unrounded rational comparison that rejects 3/10.
	facts := EmpireSliderEconomy{PlayerID: "own", Treasury: 100, Cities: []SliderCityEconomy{{ID: "city", OwnerID: "own", GrossGold: 10, NetGold: 10, WagesNeeded: 3}}}
	policy := SliderEconomyPolicy{MaximumWagePercent: .3, DeficitSpending: .1}
	got, err := AssessSliderEconomy(facts, policy)
	if err != nil || !got.Tests.Gold {
		t.Fatalf("3/10 wage boundary=%+v %v", got, err)
	}
	facts.Cities[0].NetGold = -8
	got, err = AssessSliderEconomy(facts, policy)
	if err != nil || got.Tests.Gold || got.ProjectedGold != 89 {
		t.Fatalf("negative converted commerce=%+v %v", got, err)
	}
}

func TestAssessSliderEconomyZeroIncomeAndEmptyEmpire(t *testing.T) {
	// AI-015: do not evaluate 0/0 or let its NaN comparison bypass policy.
	for _, tc := range []struct {
		name                           string
		wages, cost, franchise, upkeep int64
		want                           SliderTests
	}{
		{"empty-free", 0, 0, 0, 0, SliderTests{true, true, true, true}},
		{"positive-wages-no-income", 1, 0, 0, 0, SliderTests{true, false, true, true}},
		{"readiness-no-cities", 0, 1, 0, 0, SliderTests{false, true, true, true}},
		{"franchise-support", 0, 1, 1, 0, SliderTests{true, true, true, true}},
		{"unfunded-building-upkeep", 0, 0, 0, 1, SliderTests{true, false, true, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			facts := EmpireSliderEconomy{PlayerID: "own", ReadinessCost: tc.cost, FranchiseProduction: tc.franchise, BuildingUpkeep: tc.upkeep}
			if tc.wages > 0 {
				facts.Cities = []SliderCityEconomy{{ID: "city", OwnerID: "own", WagesNeeded: tc.wages}}
			}
			got, err := AssessSliderEconomy(facts, SliderEconomyPolicy{MaximumWagePercent: 1})
			if err != nil || got.Tests != tc.want {
				t.Fatalf("assessment=%+v %v", got, err)
			}
		})
	}
}
func TestAssessSliderEconomyAdmissionAndNumericBounds(t *testing.T) {
	for _, mutate := range []func(*EmpireSliderEconomy){
		func(e *EmpireSliderEconomy) { e.PlayerID = "" }, func(e *EmpireSliderEconomy) { e.Cities[1].OwnerID = "foreign" }, func(e *EmpireSliderEconomy) { e.Cities[1].ID = e.Cities[0].ID },
		func(e *EmpireSliderEconomy) { e.Treasury = -1 }, func(e *EmpireSliderEconomy) { e.ReadinessCost = -1 }, func(e *EmpireSliderEconomy) { e.Cities[0].WagesNeeded = -1 }, func(e *EmpireSliderEconomy) { e.Cities[0].GrossGold = -1 },
		func(e *EmpireSliderEconomy) { e.Cities[0].Happiness = math.NaN() }, func(e *EmpireSliderEconomy) { e.Cities[0].NetProduction = math.MaxInt64 },
		func(e *EmpireSliderEconomy) { e.Cities[0].GrossGold = 1 << 53; e.Cities[1].GrossGold = 1 },
	} {
		facts, policy := sliderEconomyFixture()
		mutate(&facts)
		if _, err := AssessSliderEconomy(facts, policy); err == nil {
			t.Fatal("invalid/foreign/imprecise economic facts accepted")
		}
	}
	for _, policy := range []SliderEconomyPolicy{{MaximumWagePercent: math.NaN()}, {MaximumWagePercent: 1.01}, {MaximumWagePercent: -.1}, {DeficitSpending: math.Inf(1)}, {DeficitSpending: 1.01}, {DeficitSpending: -.1}} {
		facts, _ := sliderEconomyFixture()
		if _, err := AssessSliderEconomy(facts, policy); err == nil {
			t.Fatal("invalid economic policy accepted")
		}
	}
}
