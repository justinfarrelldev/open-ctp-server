package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func TestSelectedInstallationNextStrategyRetainsAttackDistanceUntilActuallyOverwritten(t *testing.T) {
	program := selectedOriginalPolicyProgram(t)
	memory, _, err := InitializeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_STALIN")
	if err != nil {
		t.Fatal(err)
	}
	facts := strategicPolicyFacts()
	facts.Round = 75
	facts.AtWarCount = 1
	recent := true
	facts.RecentWarIncursion = &recent
	demand := retail.StrategicUnitDemand{BestAvailable: true, Desired: 1, Maximum: 2}
	facts.Offense = &demand
	facts.Defense = &demand
	facts.Ranged = &demand
	nukes, enemyNukes, island := int64(1), int64(76), int64(99)
	facts.OwnNuclearCount = &nukes
	facts.AverageSettledContinentSize = &island
	facts.Opponents = []retail.StrategicOpponent{{PlayerID: "enemy", Contact: true, NuclearCount: &enemyNukes, Complete: true}}
	memory, attack, err := AdvanceOriginalStrategicPolicy(context.Background(), program, memory, facts)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := attack.Strategy.Scalar("DistanceModifierFactor"); value != "-150" {
		t.Fatal("selected source ATTACK distance literal lost", value)
	}
	raw, err := rules.EncodeRetainedStrategy(memory.Composition)
	if err != nil {
		t.Fatal(err)
	}
	memory.Composition, err = rules.DecodeRetainedStrategy(raw)
	if err != nil {
		t.Fatal(err)
	}
	fresh := strategicPolicyFacts()
	fresh.MaximumThreat = new(int64)
	_, peace, err := AdvanceOriginalStrategicPolicy(context.Background(), program, memory, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := peace.Strategy.Scalar("DistanceModifierFactor"); value != "-150" {
		t.Fatal("Next incorrectly reset retained ATTACK distance to fresh default-50", value)
	}
	if value, _ := peace.Strategy.Scalar("DefensiveGarrisonCount"); value != "0" {
		t.Fatal("actual vanilla DEFENSE_NONE must overwrite garrison even while attack distance persists", value)
	}
}
func TestRetainedStrategicPolicySourceConstructorAndNextDoNotRebasePreviousTurn(t *testing.T) {
	program := strategicPolicyProgram(t, false)
	memory, initial, err := InitializeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_LEADER")
	if err != nil {
		t.Fatal(err)
	}
	if initial.Selection.Base != "STRATEGY_MILITARIST_DEFAULT" || len(initial.Selection.States) != 0 {
		t.Fatal("constructor ran next-strategy callbacks without actual observation", initial)
	}
	for key, want := range map[string]string{"MinSettleDistance": "4", "DefensiveGarrisonCount": "1"} {
		if value, _ := initial.Strategy.Scalar(key); value != want {
			t.Fatal("source constructor did not initialize base only", key, value)
		}
	}
	facts := strategicPolicyFacts()
	memory, first, err := AdvanceOriginalStrategicPolicy(context.Background(), program, memory, facts)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := first.Strategy.Scalar("DefensiveGarrisonCount"); value != "4" {
		t.Fatal("known high threat overlay absent", value)
	}
	zero := int64(0)
	facts.MaximumThreat = &zero
	raw, err := rules.EncodeRetainedStrategy(memory.Composition)
	if err != nil {
		t.Fatal(err)
	}
	memory.Composition, err = rules.DecodeRetainedStrategy(raw)
	if err != nil {
		t.Fatal(err)
	}
	memory, second, err := AdvanceOriginalStrategicPolicy(context.Background(), program, memory, facts)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := second.Strategy.Scalar("DefensiveGarrisonCount"); value != "4" {
		t.Fatal("later low threat incorrectly rebuilt default1 instead of source retained4", value)
	}
	early, err := program.Strategy(memory.Composition.Base, memory.Composition.Overlays)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := early.Scalar("DefensiveGarrisonCount"); value != "4" {
		t.Fatal("next early-governor caller cannot recover actual previous active policy")
	}
	barbarian, base, err := InitializeOriginalStrategicPolicy(context.Background(), program, "PERSONALITY_ZERO")
	if err != nil || barbarian.Composition.Base != "STRATEGY_BARBARIAN" || base.PersonalityOrdinal != 0 {
		t.Fatal("source constructor did not honor personality ordinal0", err)
	}
}
