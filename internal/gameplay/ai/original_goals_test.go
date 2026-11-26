package ai

import (
	"context"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/goalpolicy"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestOriginalGoalCompilerIsSharedWithoutProjectionOrEngineDependency(t *testing.T) {
	program, public := originalGoalBindingFixture(t)
	policies, err := goalpolicy.CompileOriginalGoalPolicies(context.Background(), program, goalpolicy.OrderPin{ContentHash: public.ContentHash, OrderSchemaVersion: public.OrderSchemaVersion, OrderSourceSHA256: public.OrderSourceSHA256, Orders: public.Orders})
	if err != nil {
		t.Fatal(err)
	}
	goal, known := policies.Goal("GOAL_PATROL")
	if _, err := goal.StrengthPolicy(nil); err == nil {
		t.Fatal("shared force policy defaulted absent current strategy")
	}
	if !known || goal.PriorityWeights(700).Threat != 100 || goal.PriorityWeights(700).DistanceHome != -50 || policies.RulesHash() != public.ContentHash {
		t.Fatal("shared goal closure lost source fields/pin")
	}
}

func TestRepeatedOriginalGoalBindingRequiresExactOrders(t *testing.T) {
	program, public := originalGoalBindingFixture(t)
	pin := goalpolicy.OrderPin{ContentHash: public.ContentHash, OrderSchemaVersion: public.OrderSchemaVersion, OrderSourceSHA256: public.OrderSourceSHA256, Orders: public.Orders}
	compile := func() *goalpolicy.OriginalGoalPolicies {
		p, e := goalpolicy.CompileOriginalGoalPolicies(context.Background(), program, pin)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	compile()
	if n := testing.AllocsPerRun(6, func() { compile() }); n > 4 {
		t.Fatalf("static goal binding allocated %.0f times", n)
	}
	p := compile()
	*p = goalpolicy.OriginalGoalPolicies{}
	if _, ok := compile().Goal("GOAL_EXPEL"); !ok {
		t.Fatal("caller could mutate cached policy header")
	}
	pin.Orders[0].ID = "changed"
	if _, e := goalpolicy.CompileOriginalGoalPolicies(context.Background(), program, pin); e == nil {
		t.Fatal("reused a changed order with same hash")
	}
}

func originalGoalBindingFixture(t *testing.T) (*rules.OriginalAIProgram, visibility.RulesProjection) {
	t.Helper()
	files := originalPolicyTestFiles()
	files["Goals.txt"] = []byte(`GOAL_PATROL { NoTransport RallyFirst SquadClass:CanAttack SquadClass:CanDefend TargetType:Improvement TargetType:Border TargetOwner:Self Execute ORDER_MOVE ThreatBonus 100 DistanceToHomeBonus -50 ForceMatch:Defensive }
 GOAL_FRANCHISING { AvoidWatchfulCity RemoveWhenComplete SquadClass:Special TargetType:City TargetOwner:Neutral TargetOwner:ColdEnemy TargetOwner:HotEnemy Execute ORDER_FRANCHISE EnemyValueBonus 100 ThreatenType:SpecialAttackCity ThreatenBonus 5000 ForceMatch:Special TargetProtectionWonder WONDER_ROOT }
 GOAL_EXPEL { SquadClass:CanAttack TargetType:SpecialUnit TargetOwner:Neutral TargetOwner:ColdEnemy Execute ORDER_EXPEL ForceMatch:Special }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Order", IDs: []string{"ORDER_MOVE", "ORDER_FRANCHISE", "ORDER_EXPEL"}}, {Kind: "Wonder", IDs: []string{"WONDER_ROOT"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	source, err := rules.CompileOriginalOrders([]byte(`ORDER_MOVE { Move 100 TargetPretest:MovePosition UnitPretest_None } ORDER_FRANCHISE { Gold 250 Move 100 EventName "FranchiseOrder" TargetPretest:EnemyCity UnitPretest_CanCreateFranchise Range 1 } ORDER_EXPEL { Move 100 EventName "ExpelOrder" TargetPretest:EnemySpecialUnit UnitPretest_CanExpel Range 1 }`))
	if err != nil {
		t.Fatal(err)
	}
	orders, err := rules.ProjectOriginalOrders(source)
	if err != nil {
		t.Fatal(err)
	}
	return program, visibility.RulesProjection{ContentHash: strings.Repeat("a", 64), OrderSchemaVersion: rules.OriginalOrderSchemaVersion, OrderSourceSHA256: source.SourceSHA256, Orders: orders}
}
func TestOriginalGoalBindingPreservesSourceFlagsCoefficientsAndClosedOrderReferences(t *testing.T) {
	program, public := originalGoalBindingFixture(t)
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	if policies.CatalogHash() != program.ContentHash() || policies.RulesHash() != public.ContentHash || len(policies.Goals()) != 3 {
		t.Fatal("goal/order policy lost immutable catalog/rules binding")
	}
	patrol, ok := policies.Goal("goal_patrol")
	if !ok || patrol.Ordinal != 0 || !patrol.NoTransport || !patrol.RallyFirst || patrol.RequiredClass != retail.ClassAttack|retail.ClassDefend || patrol.Targets != retail.GoalTargetImprovement|retail.GoalTargetBorder || patrol.Owners != retail.GoalOwnerSelf || patrol.PriorityWeights(1234).Priority != 1234 || patrol.PriorityWeights(1234).Threat != 100 || patrol.PriorityWeights(1234).DistanceHome != -50 {
		t.Fatalf("bound patrol source policy=%+v", patrol)
	}
	franchise, ok := policies.Goal("GOAL_FRANCHISING")
	if !ok || franchise.Ordinal != 1 || franchise.Order.Gold != 250 || franchise.Order.Range == nil || *franchise.Order.Range != 1 || franchise.CompletionPolicy(false).Actions != retail.GoalActionCreateFranchise || !franchise.CompletionPolicy(false).AvoidWatchfulCity || !franchise.RemoveWhenComplete || franchise.TargetProtectionWonderID != "WONDER_ROOT" || franchise.ThreatenBonus != 5000 {
		t.Fatalf("bound franchise source policy=%+v", franchise)
	}
	expel, ok := policies.Goal("GOAL_EXPEL")
	if !ok || expel.CompletionPolicy(true).OrderTarget != retail.GoalOrderEnemySpecialUnit || expel.DiplomacyPolicy(false).Targets != retail.GoalTargetSpecialUnit {
		t.Fatalf("bound expel source policy=%+v", expel)
	}
}
func TestOriginalGoalDynamicPolicyRequiresExplicitTargetAndOwnAlignmentInputs(t *testing.T) {
	program, public := originalGoalBindingFixture(t)
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	goal, _ := policies.Goal("GOAL_EXPEL")
	if goal.CompletionPolicy(false).ArmyTargetReference || !goal.CompletionPolicy(true).ArmyTargetReference || goal.DiplomacyPolicy(false).GoodOrNeutral || !goal.DiplomacyPolicy(true).GoodOrNeutral {
		t.Fatal("dynamic target/alignment input was cached, implicit or ignored")
	}
}

func TestOriginalGoalBindingRejectsAbsentOrdersAndOwnsReturnedPolicy(t *testing.T) {
	program, public := originalGoalBindingFixture(t)
	missing := public
	missing.Orders = public.Orders[:2]
	if _, err := CompileOriginalGoalPolicies(context.Background(), program, missing); err == nil {
		t.Fatal("goal Execute silently fell back to order database0")
	}
	missing = public
	missing.OrderSchemaVersion = ""
	if _, err := CompileOriginalGoalPolicies(context.Background(), program, missing); err == nil {
		t.Fatal("legacy order IDs invented full task policy")
	}
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	goal, _ := policies.Goal("GOAL_FRANCHISING")
	goal.Order.UnitPretest[0] = "mutated"
	*goal.Order.Range = 99
	again, _ := policies.Goal("GOAL_FRANCHISING")
	if again.Order.UnitPretest[0] != "CanCreateFranchise" || *again.Order.Range != 1 {
		t.Fatal("returned goal policy aliases immutable compiled order/profile")
	}
}
