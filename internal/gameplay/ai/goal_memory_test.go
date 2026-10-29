package ai

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/ai/retail"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/visibility"
)

func goalMemoryFixture(t *testing.T) (ControllerInput, *OriginalGoalPolicies, GoalMemory) {
	t.Helper()
	program, public := originalGoalBindingFixture(t)
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	input := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: public.ContentHash, CatalogHash: program.ContentHash(), Projection: visibility.Projection{ViewerPlayerID: "own", Revision: 1, Turn: 12, Rules: &public, World: &visibility.WorldProjection{Width: 12, Height: 12}}}
	memory, err := NewGoalMemory(context.Background(), input, policies)
	if err != nil {
		t.Fatal(err)
	}
	return input, policies, memory
}
func goalMapMemoryFixture(t *testing.T) (ControllerInput, *OriginalGoalPolicies, GoalMemory) {
	t.Helper()
	files := originalPolicyTestFiles()
	files["Goals.txt"] = []byte(`settle { TargetType:SettleLand Execute ORDER_MOVE } explore { TargetType:Unexplored Execute ORDER_MOVE } hut { TargetType:GoodyHut Execute ORDER_MOVE }`)
	catalog, err := rules.CompileOriginalAI(rules.OriginalAIInput{Files: files, References: []rules.OriginalAIReference{{Kind: "Order", IDs: []string{"ORDER_MOVE"}}}})
	if err != nil {
		t.Fatal(err)
	}
	program, err := rules.NewOriginalAIProgram(catalog)
	if err != nil {
		t.Fatal(err)
	}
	orderCatalog, err := rules.CompileOriginalOrders([]byte(`ORDER_MOVE { TargetPretest:MovePosition UnitPretest_None }`))
	if err != nil {
		t.Fatal(err)
	}
	orders, err := rules.ProjectOriginalOrders(orderCatalog)
	if err != nil {
		t.Fatal(err)
	}
	public := visibility.RulesProjection{ContentHash: strings.Repeat("a", 64), OrderSchemaVersion: rules.OriginalOrderSchemaVersion, Orders: orders}
	policies, err := CompileOriginalGoalPolicies(context.Background(), program, public)
	if err != nil {
		t.Fatal(err)
	}
	input := ControllerInput{GameID: 44, Version: engine.AIControllerVersion, RulesHash: public.ContentHash, CatalogHash: program.ContentHash(), Projection: visibility.Projection{ViewerPlayerID: "own", Revision: 1, Turn: 12, Rules: &public, World: &visibility.WorldProjection{Width: 12, Height: 12}}}
	memory, err := NewGoalMemory(context.Background(), input, policies)
	if err != nil {
		t.Fatal(err)
	}
	return input, policies, memory
}

// Scheduler::Prioritize_Goals first merges queued goals into native type lists.
// Only settlement-enabled types remove equal (actor,type,army,city,position)
// duplicates. Other callback duplicates remain distinct portable source IDs.
func TestGoalMemoryQueuesOwnedNativeCreationOrderAndRestartsBeforeMerge(t *testing.T) {
	input, policies, baseline := goalMemoryFixture(t)
	targets := []retail.MapGoalTarget{{GoalID: "GOAL_FRANCHISING", Kind: retail.MapGoalHut, X: 1, Y: 1}}
	if _, err := QueueMapGoals(context.Background(), input, baseline, policies, targets); err == nil {
		t.Fatal("target-family-incompatible source seed queued")
	}
	targets = []retail.MapGoalTarget{{GoalID: "GOAL_PATROL", Kind: retail.MapGoalChoke, X: 2, Y: 2}}
	if _, err := QueueMapGoals(context.Background(), input, baseline, policies, targets); err == nil {
		t.Fatal("border/improvement metadata became actual choke target")
	}
	// Use a dedicated source fixture with settlement/explore/hut policies below.
	input, policies, baseline = goalMapMemoryFixture(t)
	targets = []retail.MapGoalTarget{{GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}, {GoalID: "explore", Kind: retail.MapGoalExplore, X: 5, Y: 0}, {GoalID: "settle", Kind: retail.MapGoalSettle, X: 2, Y: 2}, {GoalID: "explore", Kind: retail.MapGoalExplore, X: 5, Y: 0}}
	queued, err := QueueMapGoals(context.Background(), input, baseline, policies, targets)
	if err != nil {
		t.Fatal(err)
	}
	if len(queued.Live) != 0 || len(queued.Pending) != 4 || queued.LastSequence != 4 || queued.Pending[0].ID != "retail-goal-1" || len(baseline.Pending) != 0 {
		t.Fatalf("source pending versus live/creation/ownership=%+v", queued)
	}
	raw, hash, err := EncodeGoalMemory(queued, policies)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := DecodeGoalMemory(context.Background(), raw, hash, input.Identity(), policies)
	if err != nil || !reflect.DeepEqual(restored, queued) {
		t.Fatal("pending source order/IDs changed on checkpoint restart")
	}
	merged, err := MergePendingGoals(context.Background(), input, restored, policies)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Pending) != 0 || len(merged.Live) != 3 || merged.LastSequence != 4 || merged.Live[0].ID != "retail-goal-1" || merged.Live[1].ID != "retail-goal-2" || merged.Live[2].ID != "retail-goal-4" {
		t.Fatalf("settlement-only duplicate merge/native types/sequence=%+v", merged)
	}
	foreign := input.Identity()
	foreign.PlayerID = "foreign"
	if _, err := DecodeGoalMemory(context.Background(), raw, hash, foreign, policies); err == nil {
		t.Fatal("goal roster rebound to foreign actor")
	}
}
