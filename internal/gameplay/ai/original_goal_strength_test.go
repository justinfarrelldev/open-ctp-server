package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func goalStrengthProgram(t *testing.T) *rules.OriginalAIProgram {
	t.Helper()
	files := originalPolicyTestFiles()
	files["strategies.txt"] = []byte(`base { OffensiveGarrisonCount 2 DefensiveGarrisonCount 3 RangedGarrisonCount 4 Offensive { AttackMatch 2 DefenseMatch 3 RangedMatch 4 BombardMatch 5 ValueMatch 0.5 } Defensive { AttackMatch 6 } StealthAttack { AttackMatch 7 } Bombard { AttackMatch 8 } Special { AttackMatch 9 } Harass { AttackMatch 10 } } absent {} forceonly { Offensive { AttackMatch 1 } } overlay { Offensive { AttackMatch 20 } }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

// ForceMatch is a source exact switch, NOT arbitrary bit precedence. An absent
// optional strategy getter/block must not become an uninitialized garrison or
// a null ForceMatch dereference (AI-032); constructor fields within a present
// block are known numeric zero rather than missing data.
func TestOriginalGoalNeededStrengthUsesOneActiveStrategyForceBlock(t *testing.T) {
	program := goalStrengthProgram(t)
	strategy, err := program.Strategy("base", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		attack float64
	}{{"Offensive", 2}, {"Defensive", 6}, {"StealthAttack", 7}, {"Bombard", 8}, {"Special", 9}, {"Harass", 10}} {
		goal := OriginalGoalPolicy{Targets: retail.GoalTargetCity, Owners: retail.GoalOwnerSelf, ForceMatch: []string{tc.name}, NeverSatisfied: true}
		policy, err := goal.StrengthPolicy(strategy)
		if err != nil || policy.Force.Attack != tc.attack || policy.OffensiveGarrison != 2 || policy.DefensiveGarrison != 3 || policy.RangedGarrison != 4 || !policy.TargetOwnerSelf || !policy.NeverSatisfied {
			t.Fatalf("%s source force/own counts=%+v %v", tc.name, policy, err)
		}
	}
	goal := OriginalGoalPolicy{Targets: retail.GoalTargetCity, Owners: retail.GoalOwnerSelf, ForceMatch: []string{"Offensive"}}
	policy, err := goal.StrengthPolicy(strategy)
	if err != nil || policy.Force != (retail.ForceMatch{Attack: 2, Defense: 3, Ranged: 4, Bombard: 5, Value: .5}) {
		t.Fatal("complete native double force ratios lost")
	}
	threat := int32(7)
	decision, err := retail.ComputeNeededGoalStrength(context.Background(), policy, retail.GoalStrengthFacts{Threat: &threat})
	if err != nil || !decision.Known || decision.Strength != (retail.Strength{Agents: 1, Defense: 21, Defenders: 5, RangedUnits: 4}) {
		t.Fatalf("active strategy -> needed own-city force=%+v %v", decision, err)
	}
	for _, bits := range [][]string{nil, {"Offensive", "Defensive"}, {"unknown"}} {
		goal.ForceMatch = bits
		if _, err := goal.StrengthPolicy(strategy); err == nil {
			t.Fatal("unsafe absent/compound/unknown source ForceMatch selected a block")
		}
	}
	goal.ForceMatch = []string{"Offensive"}
	absent, err := program.Strategy("absent", []string{"overlay"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := goal.StrengthPolicy(absent); err == nil {
		t.Fatal("overlay force value invented a base optional presence mask")
	}
	forceonly, err := program.Strategy("forceonly", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := goal.StrengthPolicy(forceonly); err == nil {
		t.Fatal("source own-city uninitialized optional garrison values invented")
	}
	goal.Targets |= retail.GoalTargetTradeRoute
	route, err := goal.StrengthPolicy(forceonly)
	if err != nil || route.OffensiveGarrison != 0 || route.DefensiveGarrison != 0 || route.Force.Defense != 0 {
		t.Fatal("earlier route branch consumed absent garrisons or lost present-block constructor zero")
	}
	if _, err := goal.StrengthPolicy(nil); err == nil {
		t.Fatal("missing active strategy became default force")
	}
}
func TestSelectedOriginalGoalNeededStrengthBindsAllSourceForceBlocks(t *testing.T) {
	program := selectedOriginalPolicyProgram(t)
	strategy, err := program.Strategy("STRATEGY_DEFAULT", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range program.Records("Goal") {
		goal := OriginalGoalPolicy{ForceMatch: record.Record.Values("ForceMatch")}
		if _, err := goal.StrengthPolicy(strategy); err != nil {
			t.Fatalf("selected %s force: %v", record.Record.ID, err)
		}
	}
	goal := OriginalGoalPolicy{Targets: retail.GoalTargetCity, Owners: retail.GoalOwnerSelf, ForceMatch: []string{"Defensive"}}
	policy, err := goal.StrengthPolicy(strategy)
	if err != nil || policy.Force != (retail.ForceMatch{Attack: .2, Defense: .8, Ranged: .2, Bombard: .6, Value: .7}) || policy.OffensiveGarrison != 0 || policy.DefensiveGarrison != 1 || policy.RangedGarrison != 1 {
		t.Fatalf("selected literal default defensive/garrison values=%+v %v", policy, err)
	}
	threat := int32(10)
	decision, err := retail.ComputeNeededGoalStrength(context.Background(), policy, retail.GoalStrengthFacts{Threat: &threat})
	if err != nil || !decision.Known || decision.Strength != (retail.Strength{Agents: 1, Defense: 8, Defenders: 1, RangedUnits: 1}) {
		t.Fatalf("selected default source needed force=%+v %v", decision, err)
	}
}
