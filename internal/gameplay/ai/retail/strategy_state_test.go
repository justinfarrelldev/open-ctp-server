package retail

import (
	"context"
	"reflect"
	"testing"
)

func strategicDemand(desired, maximum int64) *StrategicUnitDemand {
	return &StrategicUnitDemand{BestAvailable: true, Desired: desired, Maximum: maximum}
}
func strategicNames(states []StrategicState) []string {
	result := make([]string, len(states))
	for i, state := range states {
		result[i] = state.Strategy
	}
	return result
}
func strategicFixture() StrategicObservation {
	return StrategicObservation{ViewerID: "own", Round: 75, AtWarCount: 1, RecentWarIncursion: analysisBool(true), Offense: strategicDemand(1, 2), Defense: strategicDemand(1, 2), Ranged: strategicDemand(1, 2), OwnNuclearCount: analysisNumber(1), Opponents: []StrategicOpponent{{PlayerID: "enemy", Contact: true, NuclearCount: analysisNumber(76), Complete: true}}, AverageSettledContinentSize: analysisNumber(99), MaximumThreat: analysisNumber(50001), Personality: StrategicPersonality{Scientist: true, Chaotic: true, Evil: true, ExpansionMaximum: true, ExplorationMinimal: true}}
}
func TestSourceStrategicSelectionFullCallbackOrderAndBugExclusions(t *testing.T) {
	// Source sstateevent registers Pre callbacks in reverse of execution order:
	// GameEventHook::AddCallback inserts before equal priorities. AI-023 repairs
	// list priority inversion, integer demand division and sint16 threat narrowing.
	selection, err := SelectStrategicStates(context.Background(), strategicFixture())
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"STRATEGY_DEFEND", "STRATEGY_MAXIMUM_NUKES", "STRATEGY_ISLAND_NATION", "STRATEGY_LAUNCH_NUKES", "STRATEGY_AGRESSIVE_START", "STRATEGY_SEIGE", "STRATEGY_ATTACK", "STRATEGY_DEFENSE_VERY_HIGH", "STRATEGY_EXPLORE_NEAR", "STRATEGY_SETTLE_LARGE"}
	if selection.Base != "STRATEGY_SCIENTIST_DEFAULT" || selection.Incomplete || !reflect.DeepEqual(strategicNames(selection.States), expected) {
		t.Fatalf("selection=%+v want%v", selection, expected)
	}
	// A real fractional half activates both >=0.5 buildup and <=0.5 attack gates;
	// source integer division erroneously drops the buildup state.
	if selection.States[0].Priority != 75 || selection.States[7].Priority != 800 {
		t.Fatal("native priorities lost")
	}
}
func TestSourceStrategicRoundAndThreatBoundaries(t *testing.T) {
	for _, test := range []struct {
		round, threat       int64
		minimal, aggressive bool
		defense             string
		opening             bool
	}{{74, 10000, false, false, "NONE", true}, {74, 10001, false, false, "VERY_LOW", true}, {75, 1000, true, false, "NONE", true}, {75, 1001, true, false, "VERY_LOW", true}, {76, 5000, false, false, "NONE", false}, {76, 5001, false, false, "VERY_LOW", false}, {76, 10001, true, false, "MEDIUM", false}, {76, 25001, true, false, "HIGH", false}, {76, 50001, false, false, "HIGH", false}, {76, 50001, true, false, "VERY_HIGH", false}, {76, 50001, true, true, "HIGH", false}} {
		input := strategicFixture()
		input.Round = test.round
		input.MaximumThreat = analysisNumber(test.threat)
		input.AtWarCount = 0
		input.RecentWarIncursion = nil
		input.Personality = StrategicPersonality{ExplorationMinimal: test.minimal, Aggressive: test.aggressive}
		selected, err := SelectStrategicStates(context.Background(), input)
		if err != nil {
			t.Fatal(err)
		}
		defense, opening := "", false
		for _, state := range selected.States {
			if state.Priority == 800 {
				defense = state.Strategy
			}
			if state.Strategy == "STRATEGY_CAREFUL_START" {
				opening = true
			}
		}
		if defense != "STRATEGY_DEFENSE_"+test.defense || opening != test.opening {
			t.Fatalf("boundary%+v selection=%+v", test, selected)
		}
	}
}
func TestSourceStrategicUnknownKnowledgeAndBarbarianBypass(t *testing.T) {
	input := StrategicObservation{ViewerID: "own", Round: 76}
	selected, err := SelectStrategicStates(context.Background(), input)
	if err != nil || !selected.Incomplete || !reflect.DeepEqual(strategicNames(selected.States), []string{"STRATEGY_SETTLE_COMPACT"}) {
		t.Fatalf("unknown facts invented: %+v %v", selected, err)
	}
	input.Personality.Barbarian = true
	selected, err = SelectStrategicStates(context.Background(), input)
	if err != nil || selected.Base != "STRATEGY_BARBARIAN" || len(selected.States) != 0 || selected.Incomplete {
		t.Fatal("barbarian personality did not bypass regular selection")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SelectStrategicStates(ctx, input); err == nil {
		t.Fatal("canceled selection accepted")
	}
}
func TestStrategicStatePriorityCapOwnsOutputAndRetainsStrongest(t *testing.T) {
	states := []StrategicState{{Strategy: "150", Priority: 150}, {Strategy: "800", Priority: 800}, {Strategy: "200", Priority: 200}}
	sorted, err := PrioritizeStrategicStates(states)
	if err != nil || !reflect.DeepEqual(strategicNames(sorted), []string{"150", "200", "800"}) {
		t.Fatalf("broken source insertion retained: %+v %v", sorted, err)
	}
	for i := 0; i < 10; i++ {
		states = append(states, StrategicState{Strategy: "tie", Priority: 300})
	}
	sorted, err = PrioritizeStrategicStates(states)
	if err != nil || len(sorted) != 10 || sorted[9].Priority != 800 {
		t.Fatal("priority cap discarded a strongest state")
	}
	original := append([]StrategicState(nil), states...)
	sorted[0].Strategy = "mutated"
	if !reflect.DeepEqual(states, original) {
		t.Fatal("priority output aliases input")
	}
}
