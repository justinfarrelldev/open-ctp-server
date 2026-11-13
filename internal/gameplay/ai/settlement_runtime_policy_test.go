package ai

import (
	"context"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func settlementRuntimeProgram(t *testing.T, strategies ...string) (*rules.OriginalAIProgram, visibility.RulesProjection) {
	t.Helper()
	files := originalPolicyTestFiles()
	files["Goals.txt"] = []byte(`LAND {NeedsEscort SquadClass:Special TargetType:SettleLand TargetOwner:Self TargetOwner:NoContact Execute ORDER_SETTLE ThreatBonus -100 EnemyValueBonus -100 AlliedValueBonus 100 PowerBonus 100 DistanceToEnemyBonus 15 ChokePointBonus 100 UnexploredBonus -100 ForceMatch:Special}`)
	files["strategies.txt"] = []byte(`BASE {MinSettleScore 1 MinSettleDistance 2 DistanceModifierFactor -50 Special {AttackMatch 1 DefenseMatch 1 RangedMatch 1 BombardMatch 1 ValueMatch 1} GoalElement {Goal LAND Priority 500 MaxEval 1 MaxExec 1}}`)
	if len(strategies) > 0 {
		files["strategies.txt"] = []byte(strategies[0])
	}
	c, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Order", IDs: []string{"ORDER_SETTLE"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(c)
	if err != nil {
		t.Fatal(err)
	}
	orders, err := rules.CompileOriginalOrders([]byte(`ORDER_SETTLE {Gold 0 Move 100 EventName "SettleOrder" TargetPretest:None UnitPretest_CanSettle Range 0}`))
	if err != nil {
		t.Fatal(err)
	}
	projected, err := rules.ProjectOriginalOrders(orders)
	if err != nil {
		t.Fatal(err)
	}
	return program, visibility.RulesProjection{OrderSchemaVersion: rules.OriginalOrderSchemaVersion, OrderSourceSHA256: orders.SourceSHA256, Orders: projected}
}
func TestSettlementRuntimePolicyBindsRealNonzeroSourceTerms(t *testing.T) {
	program, p := settlementRuntimeProgram(t)
	p.ContentHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	strategy, err := program.Strategy("BASE", nil)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := CompileSettlementRuntimePolicy(context.Background(), program, strategy, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(policy.active) != 1 || policy.active[0].Priority != 500 || policy.distance != -50 || policy.settlement.MinimumDistance != 2 || policy.goals.Goals()[0].PriorityWeights(0).DistanceEnemy != 15 || policy.goals.Goals()[0].PriorityWeights(0).ChokePoint != 100 {
		t.Fatal("source fields lost", policy)
	}
}

func TestSettlementRuntimePolicyHashBindsSelectedForceCoefficients(t *testing.T) {
	program, public := settlementRuntimeProgram(t, `BASE {MinSettleScore 1 MinSettleDistance 2 DistanceModifierFactor -50 Special {AttackMatch 1 DefenseMatch 1 RangedMatch 1 BombardMatch 1 ValueMatch 1} GoalElement {Goal LAND Priority 500 MaxEval 1 MaxExec 1}} ALT {Special {AttackMatch 2 DefenseMatch 1 RangedMatch 1 BombardMatch 1 ValueMatch 1}}`)
	public.ContentHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base, err := program.Strategy("BASE", nil)
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := program.Strategy("BASE", []string{"ALT"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := CompileSettlementRuntimePolicy(context.Background(), program, base, public)
	if err != nil {
		t.Fatal(err)
	}
	q, err := CompileSettlementRuntimePolicy(context.Background(), program, overlay, public)
	if err != nil {
		t.Fatal(err)
	}
	if p.hash == q.hash {
		t.Fatal("different retained native force coefficients share scheduler policy hash")
	}
}
