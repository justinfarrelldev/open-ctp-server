package retail

import (
	"context"
	"testing"
)

func TestStrategicOwnWarIncursionFifteenRoundBoundaryAndUnknown(t *testing.T) {
	for _, test := range []struct {
		last int64
		want bool
	}{{100, true}, {86, true}, {85, false}, {-10000, false}} {
		knowledge, err := ObserveStrategicWarIncursions(100, []StrategicWarIncursion{{PlayerID: "enemy", LastRound: analysisNumber(test.last)}})
		if err != nil || !knowledge.Known || knowledge.Recent != test.want {
			t.Fatalf("incursion last%d=%+v %v", test.last, knowledge, err)
		}
	}
	knowledge, err := ObserveStrategicWarIncursions(100, []StrategicWarIncursion{{PlayerID: "unknown"}, {PlayerID: "barbarian", Barbarian: true, LastRound: analysisNumber(100)}})
	if err != nil || knowledge.Known || knowledge.Recent {
		t.Fatal("unknown current-war history/barbarian incursion fabricated recent war threat")
	}
	knowledge, err = ObserveStrategicWarIncursions(100, []StrategicWarIncursion{{PlayerID: "unknown"}, {PlayerID: "known", LastRound: analysisNumber(99)}})
	if err != nil || !knowledge.Known || !knowledge.Recent {
		t.Fatal("known recent incursion lost to unrelated unknown history")
	}
	if _, err := ObserveStrategicWarIncursions(100, []StrategicWarIncursion{{PlayerID: "enemy", LastRound: analysisNumber(101)}}); err == nil {
		t.Fatal("future incursion accepted")
	}
}

func TestStrategicSelectionNuclearThresholdsAndAuthorizedOpponents(t *testing.T) {
	for _, test := range []struct {
		count      int64
		aggressive bool
		want       string
	}{{10, true, ""}, {11, false, ""}, {11, true, "MINIMAL"}, {25, true, "MINIMAL"}, {26, false, "MINIMAL"}, {26, true, "AVERAGE"}, {50, true, "AVERAGE"}, {51, false, "AVERAGE"}, {51, true, "MAXIMUM"}, {75, false, "AVERAGE"}, {76, false, "MAXIMUM"}} {
		input := strategicFixture()
		input.Personality.Aggressive = test.aggressive
		input.Opponents[0].NuclearCount = analysisNumber(test.count)
		input.Opponents = append(input.Opponents, StrategicOpponent{PlayerID: "uncontacted", NuclearCount: analysisNumber(1000), Complete: true}, StrategicOpponent{PlayerID: "barbarian", Contact: true, Barbarian: true, NuclearCount: analysisNumber(1000), Complete: true})
		selected, err := SelectStrategicStates(context.Background(), input)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, state := range selected.States {
			if state.Priority == 100 {
				got = state.Strategy
			}
		}
		want := test.want
		if want != "" {
			want = "STRATEGY_" + want + "_NUKES"
		}
		if got != want {
			t.Fatalf("threshold%+v got%q want%q", test, got, want)
		}
	}
	input := strategicFixture()
	input.Opponents[0].Complete = false
	selection, err := SelectStrategicStates(context.Background(), input)
	if err != nil || !selection.Incomplete {
		t.Fatal("observed foreign lower bound certified complete")
	}
}
func TestStrategicSelectionDoesNotReadIrrelevantMissingDemandOrIncursion(t *testing.T) {
	input := strategicFixture()
	input.Offense = strategicDemand(2, 3)
	input.Defense = strategicDemand(2, 3)
	input.Ranged = nil
	input.RecentWarIncursion = nil
	selected, err := SelectStrategicStates(context.Background(), input)
	if err != nil || selected.Incomplete {
		t.Fatalf("irrelevant unknown demand consulted: %+v %v", selected, err)
	}
	for _, state := range selected.States {
		if state.Strategy == "STRATEGY_ATTACK" || state.Strategy == "STRATEGY_SEIGE" {
			t.Fatal("fractional two-thirds was truncated to zero")
		}
	}
}
func TestStrategicSelectionKeepsWideAggregatedThreat(t *testing.T) {
	input := strategicFixture()
	input.MaximumThreat = analysisNumber(1 << 40)
	selection, err := SelectStrategicStates(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range selection.States {
		if state.Priority == 800 && state.Strategy == "STRATEGY_DEFENSE_VERY_HIGH" {
			return
		}
	}
	t.Fatal("wide aggregate threat narrowed or failed to choose highest defense")
}

func TestStrategicSelectionRejectsWarCountBeyondPublicOpponentRoster(t *testing.T) {
	input := strategicFixture()
	input.Opponents = nil
	if _, err := SelectStrategicStates(context.Background(), input); err == nil {
		t.Fatal("known war count exceeds supplied public opponent roster")
	}
}
func TestStrategicSelectionBaseDiscoveryPrecedenceAndAdmission(t *testing.T) {
	for _, test := range []struct {
		personality StrategicPersonality
		base        string
	}{{StrategicPersonality{Scientist: true, Military: true}, "SCIENTIST"}, {StrategicPersonality{Military: true}, "MILITARIST"}, {StrategicPersonality{Economic: true}, "ECONOMIC"}, {StrategicPersonality{Ecotopian: true}, "ECOTOPIAN"}, {StrategicPersonality{Diplomatic: true}, "DIPLOMATIC"}} {
		input := strategicFixture()
		input.Personality = test.personality
		selected, err := SelectStrategicStates(context.Background(), input)
		if err != nil || selected.Base != "STRATEGY_"+test.base+"_DEFAULT" {
			t.Fatalf("base precedence%+v=%+v %v", test, selected, err)
		}
	}
	input := strategicFixture()
	input.MaximumThreat = analysisNumber(-1)
	if _, err := SelectStrategicStates(context.Background(), input); err == nil {
		t.Fatal("negative threat accepted")
	}
	if _, err := SelectStrategicStates(nil, strategicFixture()); err == nil {
		t.Fatal("nil context accepted")
	}
	if _, err := PrioritizeStrategicStates([]StrategicState{{Strategy: ""}}); err == nil {
		t.Fatal("nameless strategic overlay accepted")
	}
}
