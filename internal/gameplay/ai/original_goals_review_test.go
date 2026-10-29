package ai

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func TestSelectedOriginalGoalOrderBindingCoversAllFortyGoalRecords(t *testing.T) {
	program := selectedOriginalPolicyProgram(t)
	root := os.Getenv("CTP_ORIGINAL_AI_INSTALLATION")
	source, err := rules.LoadRetailRulesWithOriginalOrders(filepath.Join(root, "ctp2_data", "default", "gamedata"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := rules.ProjectRetailRuntime(source)
	raw, hash, err := rules.CanonicalRuntimeDefinitions(runtime)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err = rules.CompileRuntime(raw, hash)
	if err != nil {
		t.Fatal(err)
	}
	public := visibility.RulesProjection{ContentHash: runtime.ContentHash, OrderSchemaVersion: runtime.OrderSchemaVersion, OrderSourceSHA256: runtime.OrderSourceSHA256, Orders: runtime.Orders}
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	if len(policies.Goals()) != 40 {
		t.Fatal("selected goal policy admission omitted source records")
	}
	for _, goal := range policies.Goals() {
		policy, err := goal.OrderTestPolicy()
		if err != nil {
			t.Fatalf("selected native goal %s order %s: %v", goal.ID, goal.Order.ID, err)
		}
		wantRange := int64(0)
		if goal.Order.Range != nil {
			wantRange = int64(*goal.Order.Range)
		}
		if policy.Range != wantRange || policy.Teleport != goal.Order.IsTeleport {
			t.Fatal("selected goal lost native execution-order getters")
		}
	}
	franchise, ok := policies.Goal("GOAL_FRANCHISING")
	if !ok || franchise.Order.Gold != 250 || franchise.Order.Range == nil || *franchise.Order.Range != 1 || franchise.CompletionPolicy(false).Actions != retail.GoalActionCreateFranchise || franchise.ThreatenBonus != 5000 {
		t.Fatalf("selected franchise mapping=%+v", franchise)
	}
	wander, ok := policies.Goal("GOAL_WANDER")
	if !ok || wander.Targets != retail.GoalTargetRandom || wander.Owners != retail.GoalOwnerSelf|retail.GoalOwnerAlly|retail.GoalOwnerNeutral|retail.GoalOwnerColdEnemy|retail.GoalOwnerHotEnemy|retail.GoalOwnerNoContact || wander.CompletionPolicy(false).OrderTarget != retail.GoalOrderMovePosition || wander.PriorityWeights(0).DistanceEnemy != -10 {
		t.Fatalf("selected source random/all-owner/move flags=%+v", wander)
	}
	patrol, ok := policies.Goal("GOAL_PATROL")
	if !ok || patrol.Targets != retail.GoalTargetImprovement|retail.GoalTargetBorder || !patrol.NoTransport {
		t.Fatal("selected border/source task flags omitted")
	}
}
func TestOriginalGoalBindingOwnsInputsCollectionsAndRejectsMalformedPinsAndCancellation(t *testing.T) {
	program, public := originalGoalBindingFixture(t)
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	public.Orders[1].Gold = 0
	*public.Orders[1].Range = 99
	first := policies.Goals()
	first[1].ForceMatch[0] = "mutated"
	first[1].ThreatenTypes[0] = "mutated"
	again, _ := policies.Goal("GOAL_FRANCHISING")
	if again.Order.Gold != 250 || *again.Order.Range != 1 || again.ForceMatch[0] != "Special" || again.ThreatenTypes[0] != "SpecialAttackCity" {
		t.Fatal("external arrays/profile mutation changed compiled policy")
	}
	_, public = originalGoalBindingFixture(t)
	public.Orders[1].UnitPretest = []string{"Unsupported"}
	if _, err := CompileOriginalGoalPolicies(context.Background(), program, public); err == nil {
		t.Fatal("nonclosed order flag accepted by goal binding")
	}
	if _, err := CompileOriginalGoalPolicies(nil, program, public); err == nil {
		t.Fatal("nil context admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CompileOriginalGoalPolicies(ctx, program, public); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled goal/order policy compilation ran")
	}
}
